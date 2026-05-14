package app

import (
	"context"
	"fmt"
	"time"

	"github.com/satvikshrivas/medula/pkg/mac"
)

type ClaudeDesktop struct{}

func (c *ClaudeDesktop) Name() string    { return "claude" }
func (c *ClaudeDesktop) BundleID() string { return "com.anthropic.claude" }

func (c *ClaudeDesktop) Detect(ctx context.Context) (AppStatus, error) {
	running, err := mac.IsAppRunning(c.BundleID())
	if err != nil {
		return StatusUnknown, fmt.Errorf("detect claude: %w", err)
	}
	if !running {
		return StatusNotRunning, nil
	}
	return StatusRunning, nil
}

func (c *ClaudeDesktop) Focus(ctx context.Context) error {
	if err := mac.FocusApp(c.BundleID()); err != nil {
		return transientErr("focus", c.Name(), err)
	}
	return nil
}

func (c *ClaudeDesktop) Inject(ctx context.Context, prompt string) error {
	clip, err := mac.SaveClipboard()
	if err != nil {
		return transientErr("inject", c.Name(), fmt.Errorf("save clipboard: %w", err))
	}
	defer mac.RestoreWithTimeout(clip, 2*time.Second)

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
