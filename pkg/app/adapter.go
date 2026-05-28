package app

import (
	"context"
	"errors"
	"fmt"
)

type AppStatus int

const (
	StatusUnknown      AppStatus = iota
	StatusNotInstalled           // App binary not found on system
	StatusNotRunning             // Installed but process not running
	StatusRunning                // Process running but window may not be ready
	StatusReady                  // Window frontmost, accepting input
	StatusBusy                   // Generating/processing
)

func (s AppStatus) String() string {
	switch s {
	case StatusNotInstalled:
		return "not installed"
	case StatusNotRunning:
		return "not running"
	case StatusRunning:
		return "running"
	case StatusReady:
		return "ready"
	case StatusBusy:
		return "busy"
	default:
		return "unknown"
	}
}

type InputMethod int

const (
	InputClipboard InputMethod = iota
	InputAX
	InputAppleScript
)

type Capabilities struct {
	CanInject     bool
	CanDetectBusy bool
	InputMethod   InputMethod
}

type Adapter interface {
	Name() string
	BundleID() string
	Detect(ctx context.Context) (AppStatus, error)
	Focus(ctx context.Context) error
	Inject(ctx context.Context, prompt string) error
	Capabilities() Capabilities
}

type AdapterError struct {
	Op        string
	App       string
	Err       error
	Retryable bool
}

func (e *AdapterError) Error() string {
	return fmt.Sprintf("%s: %s: %v", e.Op, e.App, e.Err)
}

func (e *AdapterError) Unwrap() error {
	return e.Err
}

func IsRetryable(err error) bool {
	var ae *AdapterError
	if err == nil {
		return false
	}
	if as, ok := err.(*AdapterError); ok {
		return as.Retryable
	}
	if errors.As(err, &ae) {
		return ae.Retryable
	}
	return false
}

func notInstalledErr(app string) *AdapterError {
	return &AdapterError{Op: "detect", App: app, Err: fmt.Errorf("not installed"), Retryable: false}
}

func transientErr(op, app string, err error) *AdapterError {
	return &AdapterError{Op: op, App: app, Err: err, Retryable: true}
}

func permanentErr(op, app string, err error) *AdapterError {
	return &AdapterError{Op: op, App: app, Err: err, Retryable: false}
}
