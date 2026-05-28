package app

import (
	"context"
	"fmt"
	"time"

	"github.com/theSatvik/medula/pkg/mac"
)

type OpenCodeDesktop struct{}

func (o *OpenCodeDesktop) Name() string     { return "opencode" }
func (o *OpenCodeDesktop) BundleID() string { return "dev.warp.Warp-Stable" }

func (o *OpenCodeDesktop) Detect(ctx context.Context) (AppStatus, error) {
	return StatusRunning, nil
}

func (o *OpenCodeDesktop) Focus(ctx context.Context) error {
	if err := mac.FocusApp("dev.warp.Warp-Stable"); err != nil {
		return transientErr("focus", o.Name(), err)
	}
	return nil
}

func (o *OpenCodeDesktop) Inject(ctx context.Context, prompt string) error {
	clip, err := mac.SaveClipboard()
	if err != nil {
		return transientErr("inject", o.Name(), fmt.Errorf("save clipboard: %w", err))
	}
	defer mac.RestoreWithTimeoutIfCurrent(clip, prompt, 2*time.Second)

	if err := mac.WriteClipboard(prompt); err != nil {
		return transientErr("inject", o.Name(), fmt.Errorf("write clipboard: %w", err))
	}

	if err := o.Focus(ctx); err != nil {
		return err
	}

	select {
	case <-ctx.Done():
		return permanentErr("inject", o.Name(), ctx.Err())
	case <-time.After(300 * time.Millisecond):
	}

	if err := mac.Keystroke("v", "command down"); err != nil {
		return transientErr("inject", o.Name(), fmt.Errorf("paste: %w", err))
	}

	select {
	case <-ctx.Done():
		return permanentErr("inject", o.Name(), ctx.Err())
	case <-time.After(500 * time.Millisecond):
	}

	if err := mac.KeyCode(36); err != nil {
		return transientErr("inject", o.Name(), fmt.Errorf("return: %w", err))
	}

	return nil
}

func (o *OpenCodeDesktop) Capabilities() Capabilities {
	return Capabilities{
		CanInject:     true,
		CanDetectBusy: false,
		InputMethod:   InputClipboard,
	}
}
