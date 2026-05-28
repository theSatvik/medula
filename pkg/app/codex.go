package app

import (
	"context"
	"fmt"
	"time"

	"github.com/theSatvik/medula/pkg/mac"
)

type CodexDesktop struct{}

func (c *CodexDesktop) Name() string     { return "codex" }
func (c *CodexDesktop) BundleID() string { return "com.openai.codex" }

func (c *CodexDesktop) Detect(ctx context.Context) (AppStatus, error) {
	variants := []string{"com.openai.codex", "com.openai.Codex", "com.codex.desktop"}
	for _, bid := range variants {
		running, err := mac.IsAppRunning(bid)
		if err == nil && running {
			return StatusRunning, nil
		}
	}
	return StatusNotRunning, nil
}

func (c *CodexDesktop) Focus(ctx context.Context) error {
	if err := mac.FocusApp(c.BundleID()); err != nil {
		return transientErr("focus", c.Name(), err)
	}
	return nil
}

func (c *CodexDesktop) Inject(ctx context.Context, prompt string) error {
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

func (c *CodexDesktop) Capabilities() Capabilities {
	return Capabilities{
		CanInject:     true,
		CanDetectBusy: false,
		InputMethod:   InputClipboard,
	}
}
