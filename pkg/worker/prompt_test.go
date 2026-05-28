package worker

import (
	"errors"
	"strings"
	"testing"

	"github.com/theSatvik/medula/pkg/app"
)

func TestBuildPromptWrapsEveryPrompt(t *testing.T) {
	got := BuildPrompt("ship the fix", "work autonomously")
	if !strings.Contains(got, "work autonomously") {
		t.Fatalf("wrapped prompt missing prefix: %q", got)
	}
	if !strings.Contains(got, promptStartMarker) || !strings.Contains(got, promptEndMarker) {
		t.Fatalf("wrapped prompt missing markers: %q", got)
	}
	if !strings.Contains(got, "ship the fix") {
		t.Fatalf("wrapped prompt missing task: %q", got)
	}
}

func TestBuildPromptDoesNotDoubleWrap(t *testing.T) {
	prompt := "prefix\n\n[medula-task]\nship the fix\n[/medula-task]"
	got := BuildPrompt(prompt, "work autonomously")
	if got != prompt {
		t.Fatalf("BuildPrompt() double wrapped prompt: %q", got)
	}
}

func TestBuildPromptCanBeDisabled(t *testing.T) {
	got := BuildPrompt("ship the fix", "")
	if got != "ship the fix" {
		t.Fatalf("BuildPrompt() = %q, want original prompt", got)
	}
}

func TestLocalAutomationErrorIsNotRetryable(t *testing.T) {
	err := localAutomationError("codex", "copy response", errors.New("accessibility denied"))
	if app.IsRetryable(err) {
		t.Fatalf("localAutomationError is retryable, want non-retryable")
	}
}
