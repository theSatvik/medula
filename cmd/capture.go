package cmd

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/config"
	"github.com/satvikshrivas/medula/pkg/session"
)

var captureCmd = &cobra.Command{
	Use:   "capture",
	Short: "Capture selected text from the frontmost app and queue it",
	Long: `Captures whatever text is currently selected in the active
application (Codex, browser, terminal, etc.) and creates a
session with it.

Uses macOS Accessibility (Cmd+C) to grab the selection.
No argument needed — just select text and run:

  medula capture

Bind this to a hotkey via macOS System Settings:
  Keyboard → Keyboard Shortcuts → Services → "Medula Capture"`,
	RunE: func(cmd *cobra.Command, args []string) error {
		app, _ := cmd.Flags().GetString("app")
		if app == "" {
			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}
			app = cfg.App
		}

		text, err := captureSelectedText()
		if err != nil {
			return fmt.Errorf("capture text: %w", err)
		}

		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open session store: %w", err)
		}
		defer store.Close()

		sess, err := store.Create(text, app)
		if err != nil {
			return fmt.Errorf("create session: %w", err)
		}
		fmt.Printf("✓ queued %s (%d chars)\n", sess.QID, len(text))
		return nil
	},
}

func captureSelectedText() (string, error) {
	script := `
tell application "System Events"
	set frontApp to name of first process whose frontmost is true
end tell
tell application frontApp
	activate
end tell
delay 0.05
tell application "System Events"
	keystroke "c" using command down
end tell
delay 0.05
`
	if err := exec.Command("osascript", "-e", script).Run(); err != nil {
		return "", fmt.Errorf("copy selection via AppleScript: %w", err)
	}

	out, err := exec.Command("pbpaste").Output()
	if err != nil {
		return "", fmt.Errorf("read clipboard: %w", err)
	}

	text := strings.TrimSpace(string(out))
	if text == "" {
		return "", fmt.Errorf("no text selected or clipboard is empty")
	}
	return text, nil
}

func init() {
	captureCmd.Flags().StringP("app", "a", "", "App tag (defaults to config)")
	sessionCmd.AddCommand(captureCmd)
}
