package cmd

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"time"
	"unicode"

	"github.com/spf13/cobra"
	"github.com/theSatvik/medula/pkg/session"
)

var capApp string
var capClear bool

var captureCmd = &cobra.Command{
	Use:     "capture",
	Short:   "Capture text from current app and queue it",
	GroupID: "main",
	Long: `Captures text from the frontmost app and queues it.
App is auto-detected — prompts go to that app's queue.

  medula capture                    (auto-detect app)
  medula capture --app codex        (override)
  medula capture --clear            (queue, then clear the source input)

Press Cmd+Option+M to capture from any app via hotkey.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		appName := capApp
		bundleID := ""
		if appName == "" {
			appName, _ = detectApp()
		} else {
			bundleID = appBundleID(appName)
		}

		if appName == "" {
			return fmt.Errorf("could not detect frontmost app")
		}

		text, err := captureText(bundleID, capClear)
		if err != nil {
			return fmt.Errorf("capture: %w", err)
		}

		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open store: %w", err)
		}
		defer store.Close()

		sess, created, err := store.EnqueueNotify(text, appName)
		if err != nil {
			return fmt.Errorf("create: %w", err)
		}
		if !created {
			fmt.Printf("↺ already queued %s → %s (%d chars)\n", sess.QID, appName, len(text))
			exec.Command("osascript", "-e",
				fmt.Sprintf(`display notification "%s already queued for %s" with title "Medula"`, sess.QID, appName)).Run()
			return nil
		}
		fmt.Printf("✓ queued %s → %s (%d chars)\n", sess.QID, appName, len(text))
		exec.Command("osascript", "-e",
			fmt.Sprintf(`display notification "%s queued for %s" with title "Medula"`, sess.QID, appName)).Run()
		return nil
	},
}

func detectApp() (name, bundleID string) {
	script := `
tell application "System Events"
	set frontApp to name of first process whose frontmost is true
	set frontBundle to bundle identifier of first process whose frontmost is true
	return frontApp & "|" & frontBundle
end tell
`
	out, err := exec.Command("osascript", "-e", script).Output()
	if err != nil {
		return "unknown", ""
	}

	parts := strings.SplitN(strings.TrimSpace(string(out)), "|", 2)
	procName := parts[0]
	if len(parts) > 1 {
		bundleID = parts[1]
	}

	switch {
	case strings.EqualFold(procName, "Codex") || strings.Contains(bundleID, "codex"):
		return "codex", bundleID
	case strings.EqualFold(procName, "Claude") || strings.Contains(bundleID, "claudefordesktop") || strings.Contains(bundleID, "anthropic"):
		return "claude", bundleID
	case strings.EqualFold(procName, "Claudex") || strings.Contains(bundleID, "claudex"):
		return "claudex", bundleID
	case strings.EqualFold(procName, "Perplexity") || strings.Contains(bundleID, "perplexity"):
		return "perplexity", bundleID
	case strings.Contains(bundleID, "warp") || strings.Contains(procName, "Warp"):
		return "opencode", bundleID
	case strings.Contains(procName, "Cursor") || strings.Contains(bundleID, "cursor"):
		return "opencode", bundleID
	case strings.Contains(procName, "Terminal") || strings.Contains(bundleID, "terminal"):
		return "opencode", bundleID
	case strings.Contains(procName, "iTerm") || strings.Contains(bundleID, "iterm"):
		return "opencode", bundleID
	default:
		return procName, bundleID
	}
}

func appBundleID(app string) string {
	switch app {
	case "codex":
		return "com.openai.codex"
	case "claude":
		return "com.anthropic.claudefordesktop"
	case "claudex":
		return "com.claudex.desktop"
	case "perplexity":
		return "com.perplexity.Perplexity"
	case "opencode":
		return "dev.warp.Warp-Stable"
	default:
		return ""
	}
}

func captureText(bundleID string, clearSource bool) (string, error) {
	originalClipboard, _ := exec.Command("pbpaste").Output()
	var capturedClipboard []byte
	defer func() {
		if capturedClipboard != nil {
			restoreClipboardIfCurrent(originalClipboard, capturedClipboard)
		}
	}()

	script := ""
	if bundleID != "" {
		script = fmt.Sprintf(`
tell application id "%s"
	activate
end tell
delay 0.2
tell application "System Events"
	keystroke "a" using command down
	delay 0.15
	keystroke "c" using command down
	delay 0.15
end tell
`, bundleID)
	} else {
		script = `
tell application "System Events"
	keystroke "a" using command down
	delay 0.15
	keystroke "c" using command down
	delay 0.15
end tell
`
	}

	if err := exec.Command("osascript", "-e", script).Run(); err != nil {
		return "", fmt.Errorf("copy: %w", err)
	}

	out, err := exec.Command("pbpaste").Output()
	if err != nil {
		return "", fmt.Errorf("read clipboard: %w", err)
	}
	capturedClipboard = append([]byte(nil), out...)

	text := strings.TrimSpace(sanitizeText(string(out)))
	if text == "" {
		return "", fmt.Errorf("no text found — type in the app first, then run capture")
	}

	if clearSource {
		if err := clearCapturedInput(); err != nil {
			return "", fmt.Errorf("clear source input: %w", err)
		}
	}

	return text, nil
}

func clearCapturedInput() error {
	time.Sleep(50 * time.Millisecond)
	return exec.Command("osascript", "-e", `
tell application "System Events"
	key code 51
end tell
`).Run()
}

func restoreClipboardIfCurrent(original, expected []byte) {
	current, err := exec.Command("pbpaste").Output()
	if err != nil || !bytes.Equal(current, expected) {
		return
	}
	cmd := exec.Command("pbcopy")
	cmd.Stdin = bytes.NewReader(original)
	cmd.Run()
}

func sanitizeText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) || r == '\n' || r == '\t' || r == '\r' {
			return r
		}
		return -1
	}, s)
}

func init() {
	captureCmd.Flags().StringVarP(&capApp, "app", "a", "", "Override auto-detected app")
	captureCmd.Flags().BoolVar(&capClear, "clear", false, "Clear the source input after queueing")
	rootCmd.AddCommand(captureCmd)
}
