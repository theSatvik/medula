package app

import (
	"context"
	"fmt"
	"time"

	"github.com/theSatvik/medula/pkg/mac"
)

type ClaudeDesktop struct{}

func (c *ClaudeDesktop) Name() string     { return "claude" }
func (c *ClaudeDesktop) BundleID() string { return "com.anthropic.claudefordesktop" }

func (c *ClaudeDesktop) Detect(ctx context.Context) (AppStatus, error) {
	ids := []string{"com.anthropic.claudefordesktop", "com.anthropic.claude"}
	for _, bid := range ids {
		running, err := mac.IsAppRunning(bid)
		if err == nil && running {
			return StatusRunning, nil
		}
	}
	return StatusNotRunning, nil
}

func (c *ClaudeDesktop) Focus(ctx context.Context) error {
	ids := []string{"com.anthropic.claudefordesktop", "com.anthropic.claude"}
	for _, bid := range ids {
		if err := mac.FocusApp(bid); err == nil {
			return nil
		}
	}
	return transientErr("focus", c.Name(), fmt.Errorf("could not focus Claude"))
}

func (c *ClaudeDesktop) Inject(ctx context.Context, prompt string) error {
	clip, err := mac.SaveClipboard()
	if err != nil {
		return transientErr("inject", c.Name(), fmt.Errorf("save clipboard: %w", err))
	}
	defer mac.RestoreWithTimeoutIfCurrent(clip, prompt, 2*time.Second)

	if err := mac.WriteClipboard(prompt); err != nil {
		return transientErr("inject", c.Name(), fmt.Errorf("write clipboard: %w", err))
	}

	if err := c.Focus(ctx); err != nil {
		return err
	}

	select {
	case <-ctx.Done():
		return permanentErr("inject", c.Name(), ctx.Err())
	case <-time.After(300 * time.Millisecond):
	}

	if err := mac.Keystroke("v", "command down"); err != nil {
		return transientErr("inject", c.Name(), fmt.Errorf("paste: %w", err))
	}

	select {
	case <-ctx.Done():
		return permanentErr("inject", c.Name(), ctx.Err())
	case <-time.After(500 * time.Millisecond):
	}

	if err := mac.KeyCode(36); err != nil {
		return transientErr("inject", c.Name(), fmt.Errorf("return: %w", err))
	}

	return nil
}

func (c *ClaudeDesktop) Capabilities() Capabilities {
	return Capabilities{
		CanInject:     true,
		CanDetectBusy: false,
		InputMethod:   InputClipboard,
	}
}
