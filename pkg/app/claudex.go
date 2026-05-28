package app

import (
	"context"
	"fmt"
	"time"

	"github.com/theSatvik/medula/pkg/mac"
)

type ClaudexDesktop struct{}

func (c *ClaudexDesktop) Name() string     { return "claudex" }
func (c *ClaudexDesktop) BundleID() string { return "com.claudex.desktop" }

func (c *ClaudexDesktop) Detect(ctx context.Context) (AppStatus, error) {
	running, err := mac.IsAppRunning(c.BundleID())
	if err != nil {
		claudexVariants := []string{
			"com.claudex.desktop",
			"com.saoud.R-Chat",
			"com.claudex.claude",
		}
		for _, bid := range claudexVariants {
			running, err = mac.IsAppRunning(bid)
			if err == nil && running {
				return StatusRunning, nil
			}
		}
		return StatusUnknown, fmt.Errorf("detect claudex: %w", err)
	}
	if !running {
		return StatusNotRunning, nil
	}
	return StatusRunning, nil
}

func (c *ClaudexDesktop) Focus(ctx context.Context) error {
	if err := mac.FocusApp(c.BundleID()); err != nil {
		return transientErr("focus", c.Name(), err)
	}
	return nil
}

func (c *ClaudexDesktop) Inject(ctx context.Context, prompt string) error {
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

func (c *ClaudexDesktop) Capabilities() Capabilities {
	return Capabilities{
		CanInject:     true,
		CanDetectBusy: false,
		InputMethod:   InputClipboard,
	}
}
