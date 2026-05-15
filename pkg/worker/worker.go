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

	for attempt := 0; attempt <= w.MaxQuestionRetries; attempt++ {
		fullPrompt := sess.Prompt
		if w.PromptPrefix != "" {
			if attempt == 0 {
				fullPrompt = w.PromptPrefix + sess.Prompt
			} else {
				warning := fmt.Sprintf("You asked a question instead of deciding. I need you to make the decision yourself. You have %d more attempts.\n\n", w.MaxQuestionRetries-attempt)
				fullPrompt = warning + sess.Prompt
			}
		}

		w.setState(StateInjecting)
		if err := w.Adapter.Inject(ctx, fullPrompt); err != nil {
			return fmt.Errorf("inject: %w", err)
		}

		pollInterval := 5 * time.Second
		maxWait := w.ResponseWait
		if maxWait < 10*time.Second {
			maxWait = 10 * time.Second
		}

		log.Printf("[worker %s] attempt %d, waiting for response (max %s)", w.AppName, attempt+1, maxWait)
		deadline := time.Now().Add(maxWait)
		minDeadline := time.Now().Add(15 * time.Second)
		var prevContent string
		var stableCount int
		detected := false
		var conversationText string

		for time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(pollInterval):
			}

			rawClip, _ := exec.Command("pbpaste").Output()
			currentRaw := strings.TrimSpace(string(rawClip))

			exec.Command("osascript", "-e", `
tell application "System Events"
	keystroke "a" using command down
	delay 0.15
	keystroke "c" using command down
	delay 0.15
end tell
`).Run()

			after, _ := exec.Command("pbpaste").Output()
			content := strings.TrimSpace(string(after))

			exec.Command("pbcopy").Run()
			cmd := exec.Command("pbcopy")
			cmd.Stdin = strings.NewReader(currentRaw)
			cmd.Run()

			if len(content) <= len(sess.Prompt)+50 {
				prevContent = ""
				continue
			}

			diff := ""
			if prevContent != "" && len(content) > len(prevContent) {
				diff = strings.TrimSpace(content[len(prevContent):])
			}
			diffLower := strings.ToLower(diff)

			rlKeywords := []string{"rate limit", "rate_limited", "too many", "429", "slow down", "try again", "please wait"}
			isRateLimited := false
			var rlMsg string
			for _, kw := range rlKeywords {
				if strings.Contains(diffLower, kw) {
					isRateLimited = true
					if len(diff) > 200 {
						rlMsg = diff[:200]
					} else {
						rlMsg = diff
					}
					break
				}
			}

			if isRateLimited {
				log.Printf("[worker %s] rate limited: %s", w.AppName, rlMsg)
				func() {
					if s, e := w.openStore(); e == nil {
						defer s.Close()
						s.RateLimit(sess.QID, rlMsg)
					}
				}()
				return fmt.Errorf("rate limited: %s", rlMsg)
			}

			if content == prevContent {
				stableCount++
				if stableCount >= 2 && time.Now().After(minDeadline) {
					log.Printf("[worker %s] response stable, detected", w.AppName)
					conversationText = content
					detected = true
					break
				}
			} else {
				stableCount = 0
				prevContent = content
			}
		}

		if !detected {
			log.Printf("[worker %s] no response detected — likely rate limited", w.AppName)
			return &app.AdapterError{Op: "response", App: w.AppName,
				Err: fmt.Errorf("no response (rate limited or app busy)"), Retryable: true}
		}

		if w.PromptPrefix == "" || attempt >= w.MaxQuestionRetries {
			log.Printf("[worker %s] response detected", w.AppName)
			return nil
		}

		if !asksQuestion(conversationText, sess.Prompt) {
			log.Printf("[worker %s] response detected (no questions)", w.AppName)
			return nil
		}

		log.Printf("[worker %s] AI asked a question, retrying with stronger instructions (attempt %d/%d)", w.AppName, attempt+1, w.MaxQuestionRetries)
	}

	return fmt.Errorf("AI keeps asking questions after %d retries, needs input", w.MaxQuestionRetries+1)
}

func checkResponseViaClipboard(originalPrompt, bundleID string) (string, bool, bool, string) {
	clip, _ := exec.Command("pbpaste").Output()
	before := strings.TrimSpace(string(clip))

	activateScript := ""
	if bundleID != "" {
		activateScript = fmt.Sprintf(`
tell application id "%s"
	activate
end tell
delay 0.3
`, bundleID)
	}
	fullScript := activateScript + `
tell application "System Events"
	keystroke "a" using command down
	delay 0.15
	keystroke "c" using command down
	delay 0.15
end tell
`
	exec.Command("osascript", "-e", fullScript).Run()

	after, _ := exec.Command("pbpaste").Output()
	afterStr := strings.TrimSpace(string(after))

	cmd := exec.Command("pbcopy")
	cmd.Stdin = strings.NewReader(before)
	cmd.Run()

	if len(afterStr) <= len(originalPrompt)+50 {
		return "", false, false, ""
	}

	newContent := strings.TrimSpace(strings.TrimPrefix(afterStr, originalPrompt))
	lower := strings.ToLower(newContent)

	rateLimitKeywords := []string{
		"rate limit", "rate_limit", "rate-limited", "rate_limited",
		"too many requests", "too many", "429",
		"slow down", "try again", "please wait",
	}
	for _, kw := range rateLimitKeywords {
		if strings.Contains(lower, kw) {
			msg := newContent
			if len(msg) > 200 {
				msg = msg[:200]
			}
			return "", true, true, msg
		}
	}

	return afterStr, true, false, ""
}

func asksQuestion(content, originalPrompt string) bool {
	response := strings.TrimSpace(strings.TrimPrefix(content, originalPrompt))
	if response == "" {
		return false
	}
	response = strings.TrimSpace(response)

	lastLine := response
	lines := strings.Split(response, "\n")
	if len(lines) > 1 {
		lastLine = strings.TrimSpace(lines[len(lines)-1])
	}

	if strings.HasSuffix(lastLine, "?") {
		return true
	}

	questionStarters := []string{"which", "what", "how", "could you", "can you", "would you", "do you", "please specify", "please choose", "please select", "pick one", "choose one", "select one"}
	lower := strings.ToLower(lastLine)
	for _, qs := range questionStarters {
		if strings.HasPrefix(lower, qs) {
			return true
		}
		if strings.Contains(lower, qs) && strings.HasSuffix(lastLine, "?") {
			return true
		}
	}

	qs := strings.Count(response, "?")
	if qs >= 2 {
		return true
	}

	return false
}

func (w *Worker) setState(s State) {
	w.state = s
	select {
	case w.stateCh <- s:
	default:
	}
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
