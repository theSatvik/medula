package cmd

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCaptureWorkflowUsesAbsoluteBinaryPath(t *testing.T) {
	got := captureWorkflowDocument("/tmp/Medula Build/medula")
	if !strings.Contains(got, "&#39;/tmp/Medula Build/medula&#39; capture --clear") {
		t.Fatalf("workflow does not use quoted absolute binary path:\n%s", got)
	}
	if strings.Contains(got, "\nmedula capture --clear") {
		t.Fatalf("workflow still calls medula by PATH:\n%s", got)
	}
}

func TestMedulaExecutablePathPrefersWrapper(t *testing.T) {
	wrapper := filepath.Join(t.TempDir(), "bin", "medula")
	t.Setenv("MEDULA_WRAPPER", wrapper)

	got, err := medulaExecutablePath()
	if err != nil {
		t.Fatalf("medulaExecutablePath() error = %v", err)
	}
	if got != wrapper {
		t.Fatalf("medulaExecutablePath() = %q, want %q", got, wrapper)
	}
}

func TestSetupStateMissingSummary(t *testing.T) {
	state := setupState{CaptureServiceInstalled: true}
	if state.Ready() {
		t.Fatal("setupState.Ready() = true, want false")
	}
	got := state.MissingSummary()
	for _, want := range []string{"hotkey", "Accessibility permission"} {
		if !strings.Contains(got, want) {
			t.Fatalf("MissingSummary() = %q, want %q", got, want)
		}
	}
	if strings.Contains(got, "capture service") {
		t.Fatalf("MissingSummary() = %q, did not expect capture service", got)
	}
}

func TestSetupStateReady(t *testing.T) {
	state := setupState{
		CaptureServiceInstalled: true,
		HotkeyRegistered:        true,
		AccessibilityGranted:    true,
	}
	if !state.Ready() {
		t.Fatal("setupState.Ready() = false, want true")
	}
	if got := state.MissingSummary(); got != "nothing" {
		t.Fatalf("MissingSummary() = %q, want nothing", got)
	}
}
