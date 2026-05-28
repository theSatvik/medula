package worker

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/theSatvik/medula/pkg/app"
	"github.com/theSatvik/medula/pkg/session"
)

// macOS focus and clipboard state are global, so automation must not overlap.
var globalInjectMu sync.Mutex

type State int

const (
	StateIdle State = iota
	StateStarting
	StateRunning
	StateInjecting
	StateFailed
	StateStopped
)

func (s State) String() string {
	switch s {
	case StateIdle:
		return "idle"
	case StateStarting:
		return "starting"
	case StateRunning:
		return "running"
	case StateInjecting:
		return "injecting"
	case StateFailed:
		return "failed"
	case StateStopped:
		return "stopped"
	default:
		return "unknown"
	}
}

type Worker struct {
	AppName      string
	Adapter      app.Adapter
	PollInterval time.Duration
	Cooldown     time.Duration
	ResponseWait time.Duration
	MaxRetries   int
	PromptPrefix string

	mu       sync.Mutex
	state    State
	stateCh  chan State
	jobsDone int
	lastErr  error
}

func New(appName string, adapter app.Adapter) *Worker {
	return &Worker{
		AppName:      appName,
		Adapter:      adapter,
		PollInterval: 5 * time.Second,
		Cooldown:     15 * time.Second,
		ResponseWait: 30 * time.Second,
		MaxRetries:   3,
		PromptPrefix: DefaultPromptPrefix,
		state:        StateIdle,
		stateCh:      make(chan State, 4),
	}
}

func (w *Worker) State() State {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.state
}

func (w *Worker) JobsDone() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.jobsDone
}

func (w *Worker) LastError() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.lastErr
}

func (w *Worker) openStore() (*session.Store, error) {
	return session.NewStore(session.DefaultDBPath())
}

func (w *Worker) Start(ctx context.Context) {
	w.setState(StateStarting)

	status, err := w.Adapter.Detect(ctx)
	if err != nil || status == app.StatusNotInstalled {
		if err != nil {
			w.setLastError(fmt.Errorf("adapter detect: %w", err))
		} else {
			w.setLastError(fmt.Errorf("adapter %s is not installed", w.AppName))
		}
		w.setState(StateFailed)
		return
	}

	w.setState(StateIdle)
	emptyCount := 0

	for {
		select {
		case <-ctx.Done():
			w.setState(StateStopped)
			return
		default:
		}

		paused := false
		func() {
			if s, e := w.openStore(); e == nil {
				defer s.Close()
				if p, _ := s.IsPaused(w.AppName); p {
					paused = true
				}
			}
		}()
		if paused {
			emptyCount = backoffSleep(emptyCount, w.PollInterval)
			continue
		}

		var sess *session.Session
		func() {
			if s, e := w.openStore(); e == nil {
				defer s.Close()
				sess, _ = s.Next(w.AppName)
			}
		}()
		if sess == nil {
			func() {
				if s, e := w.openStore(); e == nil {
					defer s.Close()
					w.autoRetryFailed(s)
				}
			}()
			emptyCount = backoffSleep(emptyCount, w.PollInterval)
			continue
		}
		emptyCount = 0

		w.setState(StateRunning)
		err = w.execute(ctx, sess)
		if ctx.Err() != nil {
			w.setState(StateStopped)
			return
		}
		if err != nil {
			w.setLastError(err)
			if strings.Contains(err.Error(), "needs input") {
				if s, e := w.openStore(); e == nil {
					s.UpdateStatus(sess.QID, session.StatusNeedsInput)
					s.Close()
				}
				log.Printf("[worker %s] %s needs input", w.AppName, sess.QID)
			} else if rlErr, ok := asRateLimitError(err); ok {
				if s, e := w.openStore(); e == nil {
					if e := s.RateLimit(sess.QID, rlErr.message); e != nil {
						log.Printf("[worker %s] %s rate-limit update failed: %v", w.AppName, sess.QID, e)
					}
					s.Close()
				}
				delay := session.ParseRateLimitDuration(rlErr.message)
				if delay > 0 {
					log.Printf("[worker %s] %s rate limited for %s", w.AppName, sess.QID, delay.Round(time.Second))
				} else {
					log.Printf("[worker %s] %s rate limited", w.AppName, sess.QID)
				}
			} else if isRetryable(err) && sess.RetryCount < w.MaxRetries {
				if s, e := w.openStore(); e == nil {
					if _, e := s.RetryWithError(sess.QID, retryReason(err)); e != nil {
						log.Printf("[worker %s] %s retry update failed: %v", w.AppName, sess.QID, e)
					}
					s.Close()
				}
				log.Printf("[worker %s] %s retry #%d", w.AppName, sess.QID, sess.RetryCount+1)
			} else {
				if s, e := w.openStore(); e == nil {
					s.Fail(sess.QID, err.Error())
					s.Close()
				}
				log.Printf("[worker %s] %s failed: %v", w.AppName, sess.QID, err)
			}
		} else {
			if s, e := w.openStore(); e == nil {
				s.Complete(sess.QID, "")
				s.Close()
			}
			jobsDone := w.incrementJobsDone()
			log.Printf("[worker %s] %s done (%d total)", w.AppName, sess.QID, jobsDone)
		}

		select {
		case <-ctx.Done():
			w.setState(StateStopped)
			return
		case <-time.After(w.Cooldown):
		}

		w.setState(StateIdle)
	}
}

func (w *Worker) execute(ctx context.Context, sess *session.Session) error {
	status, err := w.Adapter.Detect(ctx)
	if err != nil {
		return fmt.Errorf("detect before inject: %w", err)
	}

	fullPrompt := BuildPrompt(sess.Prompt, w.PromptPrefix)

	globalInjectMu.Lock()
	savedClip, err := exec.Command("pbpaste").Output()
	if err != nil {
		globalInjectMu.Unlock()
		return localAutomationError(w.AppName, "save clipboard", err)
	}

	if status == app.StatusNotRunning {
		if err := w.Adapter.Focus(ctx); err != nil {
			globalInjectMu.Unlock()
			return fmt.Errorf("focus before inject: %w", err)
		}
	}

	w.setState(StateInjecting)
	if err := w.Adapter.Inject(ctx, fullPrompt); err != nil {
		globalInjectMu.Unlock()
		return fmt.Errorf("inject: %w", err)
	}

	globalInjectMu.Unlock()

	maxWait := w.ResponseWait
	if maxWait < 10*time.Second {
		maxWait = 10 * time.Second
	}

	log.Printf("[worker %s] waiting %s for response", w.AppName, maxWait)

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(maxWait):
	}

	afterClip, err := w.captureResponse(ctx, savedClip)
	if err != nil {
		return err
	}

	responseText, promptVisible := responseTextAfterPrompt(afterClip, sess.Prompt, fullPrompt)
	if msg, ok := detectRateLimit(responseText); ok {
		return &rateLimitError{message: msg}
	}
	if !promptVisible {
		if msg, ok := detectRateLimit(afterClip); ok {
			return &rateLimitError{message: msg}
		}
	}
	if responseText == "" || len(responseText) < 20 {
		log.Printf("[worker %s] no response — backoff", w.AppName)
		return &app.AdapterError{Op: "response", App: w.AppName,
			Err: fmt.Errorf("ui scan fallback: no visible response or rate-limit reset text"), Retryable: true}
	}

	log.Printf("[worker %s] response detected", w.AppName)
	return nil
}

func (w *Worker) captureResponse(ctx context.Context, savedClip []byte) (response string, retErr error) {
	globalInjectMu.Lock()
	defer globalInjectMu.Unlock()

	if err := writeClipboardBytes(nil); err != nil {
		return "", localAutomationError(w.AppName, "clear clipboard before response capture", err)
	}
	expectedClip := []byte{}
	defer func() {
		if err := restoreClipboardBytesIfCurrent(savedClip, expectedClip); err != nil && retErr == nil {
			retErr = localAutomationError(w.AppName, "restore clipboard", err)
		}
	}()

	if err := w.Adapter.Focus(ctx); err != nil {
		return "", localAutomationError(w.AppName, "focus before response capture", err)
	}
	time.Sleep(200 * time.Millisecond)

	if err := exec.Command("osascript", "-e", `
tell application "System Events"
	keystroke "a" using command down
	delay 0.15
	keystroke "c" using command down
	delay 0.15
end tell
`).Run(); err != nil {
		return "", localAutomationError(w.AppName, "copy response", err)
	}

	after, err := exec.Command("pbpaste").Output()
	if err != nil {
		return "", localAutomationError(w.AppName, "read response clipboard", err)
	}
	expectedClip = append([]byte(nil), after...)
	return strings.TrimSpace(string(after)), nil
}

func writeClipboardBytes(data []byte) error {
	cmd := exec.Command("pbcopy")
	cmd.Stdin = bytes.NewReader(data)
	return cmd.Run()
}

func restoreClipboardBytesIfCurrent(original, expected []byte) error {
	current, err := exec.Command("pbpaste").Output()
	if err != nil {
		return err
	}
	if !bytes.Equal(current, expected) {
		return nil
	}
	return writeClipboardBytes(original)
}

func localAutomationError(appName, op string, err error) error {
	return &app.AdapterError{Op: op, App: appName, Err: err, Retryable: false}
}

func backoffSleep(emptyCount int, base time.Duration) int {
	n := emptyCount + 1
	if n > 12 {
		n = 12
	}
	time.Sleep(base * time.Duration(n))
	return emptyCount + 1
}

func isRetryable(err error) bool {
	return app.IsRetryable(err)
}

func retryReason(err error) string {
	if err == nil {
		return "retry scheduled"
	}
	return "retry backoff: " + err.Error()
}

func (w *Worker) setState(s State) {
	w.mu.Lock()
	w.state = s
	w.mu.Unlock()
	select {
	case w.stateCh <- s:
	default:
	}
}

func (w *Worker) setLastError(err error) {
	w.mu.Lock()
	w.lastErr = err
	w.mu.Unlock()
}

func (w *Worker) incrementJobsDone() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.jobsDone++
	return w.jobsDone
}

func (w *Worker) autoRetryFailed(s *session.Store) {
	for _, status := range []session.Status{session.StatusFailed, session.StatusRateLimited} {
		sessions, err := s.List(w.AppName, status)
		if err != nil {
			continue
		}
		for _, sess := range sessions {
			if status == session.StatusFailed && sess.RetryCount >= w.MaxRetries {
				continue
			}
			if sess.NextRetryAt != nil && time.Now().Before(*sess.NextRetryAt) {
				continue
			}
			if status == session.StatusRateLimited {
				s.UpdateStatus(sess.QID, session.StatusPending)
				log.Printf("[worker %s] rate limit expired for %s", w.AppName, sess.QID)
				continue
			}
			s.Retry(sess.QID)
			log.Printf("[worker %s] auto-retry %s (%s, #%d)", w.AppName, sess.QID, status, sess.RetryCount+1)
		}
	}
}
