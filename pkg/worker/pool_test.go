package worker

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/theSatvik/medula/pkg/app"
)

type failingDetectAdapter struct{}

func (f failingDetectAdapter) Name() string { return "test-failing-detect" }
func (f failingDetectAdapter) BundleID() string {
	return "test.failing.detect"
}
func (f failingDetectAdapter) Detect(ctx context.Context) (app.AppStatus, error) {
	return app.StatusUnknown, errors.New("detect failed")
}
func (f failingDetectAdapter) Focus(ctx context.Context) error { return nil }
func (f failingDetectAdapter) Inject(ctx context.Context, prompt string) error {
	return nil
}
func (f failingDetectAdapter) Capabilities() app.Capabilities {
	return app.Capabilities{CanInject: true}
}

func TestPoolStartReportsWorkerDetectFailure(t *testing.T) {
	app.Register("test-failing-detect", func() app.Adapter {
		return failingDetectAdapter{}
	})

	pool := NewPool()
	err := pool.Start("test-failing-detect")
	if err == nil {
		t.Fatal("Start() error = nil, want detect failure")
	}
	if !strings.Contains(err.Error(), "detect failed") {
		t.Fatalf("Start() error = %q, want detect failure", err)
	}
	if pool.Status("test-failing-detect") != nil {
		t.Fatal("failed worker still registered")
	}
}
