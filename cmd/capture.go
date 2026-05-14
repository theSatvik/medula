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
	Short: "Capture text from the frontmost input field and queue it",
	Long: `Captures text from whatever input field is focused and queues it.

  medula capture

Works by: Cmd+A (select all) → Cmd+C (copy) → queue.
No app name needed — queue is unified.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		text, err := captureText()
		if err != nil {
			return fmt.Errorf("capture: %w", err)
		}

		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open session store: %w", err)
		}
		defer store.Close()

		sess, err := store.Create(text, "")
		if err != nil {
			return fmt.Errorf("create session: %w", err)
		}
		fmt.Printf("✓ queued %s (%d chars)\n", sess.QID, len(text))
		exec.Command("osascript", "-e",
			fmt.Sprintf(`display notification "%s queued in Medula" with title "Medula"`, sess.QID)).Run()
		return nil
	},
}

func captureText() (string, error) {
	script := `
tell application "System Events"
	keystroke "a" using command down
	delay 0.1
	keystroke "c" using command down
	delay 0.1
end tell
`
	if err := exec.Command("osascript", "-e", script).Run(); err != nil {
		return "", fmt.Errorf("copy selection: %w", err)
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
	rootCmd.AddCommand(captureCmd)
}
