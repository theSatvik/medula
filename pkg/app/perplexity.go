package app

import (
	"context"
	"fmt"
	"time"

	"github.com/theSatvik/medula/pkg/mac"
)

type PerplexityDesktop struct{}

func (p *PerplexityDesktop) Name() string     { return "perplexity" }
func (p *PerplexityDesktop) BundleID() string { return "com.perplexity.Perplexity" }

func (p *PerplexityDesktop) Detect(ctx context.Context) (AppStatus, error) {
	running, err := mac.IsAppRunning(p.BundleID())
	if err != nil {
		return StatusUnknown, fmt.Errorf("detect perplexity: %w", err)
	}
	if !running {
		return StatusNotRunning, nil
	}
	return StatusRunning, nil
}

func (p *PerplexityDesktop) Focus(ctx context.Context) error {
	if err := mac.FocusApp(p.BundleID()); err != nil {
		return transientErr("focus", p.Name(), err)
	}
	return nil
}

func (p *PerplexityDesktop) Inject(ctx context.Context, prompt string) error {
	clip, err := mac.SaveClipboard()
	if err != nil {
		return transientErr("inject", p.Name(), fmt.Errorf("save clipboard: %w", err))
	}
	defer mac.RestoreWithTimeoutIfCurrent(clip, prompt, 2*time.Second)

	if err := mac.WriteClipboard(prompt); err != nil {
		return transientErr("inject", p.Name(), fmt.Errorf("write clipboard: %w", err))
	}

	if err := p.Focus(ctx); err != nil {
		return err
	}

	select {
	case <-ctx.Done():
		return permanentErr("inject", p.Name(), ctx.Err())
	case <-time.After(300 * time.Millisecond):
	}

	if err := mac.Keystroke("v", "command down"); err != nil {
		return transientErr("inject", p.Name(), fmt.Errorf("paste: %w", err))
	}

	select {
	case <-ctx.Done():
		return permanentErr("inject", p.Name(), ctx.Err())
	case <-time.After(500 * time.Millisecond):
	}

	if err := mac.KeyCode(36); err != nil {
		return transientErr("inject", p.Name(), fmt.Errorf("return: %w", err))
	}

	return nil
}

func (p *PerplexityDesktop) Capabilities() Capabilities {
	return Capabilities{
		CanInject:     true,
		CanDetectBusy: false,
		InputMethod:   InputClipboard,
	}
}
