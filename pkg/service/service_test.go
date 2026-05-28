package service

import (
	"strings"
	"testing"
	"time"
)

func TestProgramArguments(t *testing.T) {
	args := ProgramArguments(Config{
		BinaryPath:   "/usr/local/bin/medula",
		Workers:      []string{"codex", "claude"},
		Cooldown:     10 * time.Second,
		ResponseWait: 45 * time.Second,
		PromptPrefix: "context",
		ProxyPort:    8443,
	})

	want := []string{
		"/usr/local/bin/medula",
		"daemon",
		"--worker",
		"codex",
		"--worker",
		"claude",
		"--cooldown",
		"10s",
		"--response-time",
		"45s",
		"--prompt-prefix",
		"context",
		"--proxy",
		"8443",
	}
	if len(args) != len(want) {
		t.Fatalf("len(args) = %d, want %d: %v", len(args), len(want), args)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("args[%d] = %q, want %q", i, args[i], want[i])
		}
	}
}

func TestPlistEscapesProgramArguments(t *testing.T) {
	got := plist(Config{
		BinaryPath:   "/tmp/medula",
		PromptPrefix: `a < b && c > d`,
	})

	if !strings.Contains(got, "<string>/tmp/medula</string>") {
		t.Fatalf("plist missing binary path: %s", got)
	}
	if !strings.Contains(got, "a &lt; b &amp;&amp; c &gt; d") {
		t.Fatalf("plist did not escape prompt prefix: %s", got)
	}
	if strings.Contains(got, "<key>KeepAlive</key>") {
		t.Fatalf("plist should not keep the daemon alive after explicit stop: %s", got)
	}
}
