package cmd

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/session"
)

var captureCmd = &cobra.Command{
	Use:   "capture",
	Short: "Capture text from the frontmost app's input field and queue it",
	Long: `Captures text from whatever input field is focused in the active
application (AI desktop app, browser, etc.) and queues it.

The frontmost app name is auto-detected as the session tag.

  medula capture

Works by: Cmd+A (select all in focused input) → Cmd+C (copy) → queue.
Bind to a hotkey via 'medula setup'.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		text, app, err := captureSelectedText()
		if err != nil {
			return fmt.Errorf("capture: %w", err)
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
		fmt.Printf("✓ queued %s (%s, %d chars)\n", sess.QID, app, len(text))
		exec.Command("osascript", "-e",
			fmt.Sprintf(`display notification "%s queued in Medula" with title "Medula"`, sess.QID)).Run()
		return nil
	},
}

func captureSelectedText() (text, app string, err error) {
	script := `
tell application "System Events"
	set frontApp to name of first process whose frontmost is true
end tell
tell application frontApp
	activate
end tell
delay 0.1
tell application "System Events"
	keystroke "a" using command down
end tell
delay 0.1
tell application "System Events"
	keystroke "c" using command down
end tell
delay 0.1
`
	if err := exec.Command("osascript", "-e", script).Run(); err != nil {
		return "", "", fmt.Errorf("copy selection: %w", err)
	}

	out, err := exec.Command("pbpaste").Output()
	if err != nil {
		return "", "", fmt.Errorf("read clipboard: %w", err)
	}

	text = strings.TrimSpace(string(out))
	if text == "" {
		return "", "", fmt.Errorf("no text selected or clipboard is empty")
	}

	detectScript := `
tell application "System Events"
	set frontApp to name of first process whose frontmost is true
	return frontApp
end tell
`
	appOut, err := exec.Command("osascript", "-e", detectScript).Output()
	if err != nil {
		app = "unknown"
	} else {
		app = strings.TrimSpace(string(appOut))
	}

	return text, app, nil
}

func init() {
	sessionCmd.AddCommand(captureCmd)
}
