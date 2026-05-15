package worker

import (
	"context"
	"fmt"
	"log"
	"os/exec"
	"strings"
	"time"

	"github.com/satvikshrivas/medula/pkg/app"
	"github.com/satvikshrivas/medula/pkg/session"
)

type State int

const (
	StateIdle      State = iota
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
	PromptPrefix       string
	MaxQuestionRetries int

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
		PromptPrefix:       "",
		MaxQuestionRetries: 2,
		state:        StateIdle,
		stateCh:      make(chan State, 4),
	}
}

func (w *Worker) State() State   { return w.state }
func (w *Worker) JobsDone() int  { return w.jobsDone }
func (w *Worker) LastError() error { return w.lastErr }

func (w *Worker) openStore() (*session.Store, error) {
	return session.NewStore(session.DefaultDBPath())
}

func (w *Worker) Start(ctx context.Context) {
	w.setState(StateStarting)

	status, err := w.Adapter.Detect(ctx)
	if err != nil || status == app.StatusNotInstalled {
		w.lastErr = fmt.Errorf("adapter detect: %w", err)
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
		if err != nil {
			w.lastErr = err
			if strings.Contains(err.Error(), "needs input") {
				if s, e := w.openStore(); e == nil {
					s.UpdateStatus(sess.QID, session.StatusNeedsInput)
					s.Close()
				}
				log.Printf("[worker %s] %s needs input", w.AppName, sess.QID)
			} else if strings.Contains(err.Error(), "rate limited") {
				log.Printf("[worker %s] %s rate limited (already set by worker)", w.AppName, sess.QID)
			} else if isRetryable(err) && sess.RetryCount < w.MaxRetries {
				if s, e := w.openStore(); e == nil {
					s.Retry(sess.QID)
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
			w.jobsDone++
			log.Printf("[worker %s] %s done (%d total)", w.AppName, sess.QID, w.jobsDone)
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
	if status == app.StatusNotRunning {
		if err := w.Adapter.Focus(ctx); err != nil {
			return fmt.Errorf("focus before inject: %w", err)
		}
	}

	fullPrompt := sess.Prompt
	if w.PromptPrefix != "" {
		fullPrompt = w.PromptPrefix + sess.Prompt
	}

	w.setState(StateInjecting)
	if err := w.Adapter.Inject(ctx, fullPrompt); err != nil {
		return fmt.Errorf("inject: %w", err)
	}

	maxWait := w.ResponseWait
	if maxWait < 10*time.Second {
		maxWait = 10 * time.Second
	}

	log.Printf("[worker %s] waiting %s for response", w.AppName, maxWait)

	select {
	case <-ctx.Done():
		return nil
	case <-time.After(maxWait):
	}

	clip, _ := exec.Command("pbpaste").Output()
	beforeClip := strings.TrimSpace(string(clip))

	exec.Command("osascript", "-e", `
tell application "System Events"
	keystroke "a" using command down
	delay 0.15
	keystroke "c" using command down
	delay 0.15
end tell
`).Run()

	after, _ := exec.Command("pbpaste").Output()
	afterClip := strings.TrimSpace(string(after))

	restore := exec.Command("pbcopy")
	restore.Stdin = strings.NewReader(beforeClip)
	restore.Run()

	if afterClip == "" || len(afterClip) <= len(beforeClip)+10 {
		log.Printf("[worker %s] no response — backoff", w.AppName)
		return &app.AdapterError{Op: "response", App: w.AppName,
			Err: fmt.Errorf("no response"), Retryable: true}
	}

	log.Printf("[worker %s] response detected", w.AppName)
	return nil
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

func (w *Worker) setState(s State) {
	w.state = s
	select {
	case w.stateCh <- s:
	default:
	}
}

func (w *Worker) autoRetryFailed(s *session.Store) {
	for _, status := range []session.Status{session.StatusFailed, session.StatusRateLimited} {
		sessions, err := s.List(w.AppName, status)
		if err != nil {
			continue
		}
		for _, sess := range sessions {
			if sess.RetryCount >= w.MaxRetries {
				continue
			}
			if sess.NextRetryAt != nil && time.Now().Before(*sess.NextRetryAt) {
				continue
			}
			s.Retry(sess.QID)
			log.Printf("[worker %s] auto-retry %s (%s, #%d)", w.AppName, sess.QID, status, sess.RetryCount+1)
		}
	}
}

