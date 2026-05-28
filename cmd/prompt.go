package cmd

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
	"github.com/theSatvik/medula/pkg/config"
	"github.com/theSatvik/medula/pkg/session"
)

var promptCmd = &cobra.Command{
	Use:     "prompt",
	Short:   "Open a dialog to type a prompt and queue it",
	GroupID: "admin",
	Hidden:  true,
	Long: `Opens a macOS dialog box where you can type or paste a prompt.
No hotkey needed — runs from any terminal.

  medula prompt
  medula prompt --app claude

The dialog remembers your app choice for the session.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		app, _ := cmd.Flags().GetString("app")
		if app == "" {
			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}
			app = cfg.App
		}

		text, err := dialogPrompt(app)
		if err != nil {
			return fmt.Errorf("dialog: %w", err)
		}
		if text == "" {
			fmt.Println("  Cancelled.")
			return nil
		}

		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open store: %w", err)
		}
		defer store.Close()

		sess, created, err := store.EnqueueNotify(text, app)
		if err != nil {
			return fmt.Errorf("create session: %w", err)
		}
		if !created {
			fmt.Printf("↺ already queued %s (%s, %d chars)\n", sess.QID, app, len(text))
			exec.Command("osascript", "-e",
				fmt.Sprintf(`display notification "%s already queued in Medula" with title "Medula"`, sess.QID)).Run()
			return nil
		}
		fmt.Printf("✓ queued %s (%s, %d chars)\n", sess.QID, app, len(text))
		exec.Command("osascript", "-e",
			fmt.Sprintf(`display notification "%s queued in Medula" with title "Medula"`, sess.QID)).Run()
		return nil
	},
}

func dialogPrompt(app string) (string, error) {
	script := fmt.Sprintf(`
set theResponse to display dialog "Enter your prompt for %s:" default answer "" buttons {"Cancel", "Queue"} default button "Queue" cancel button "Cancel"
return text returned of theResponse
`, app)
	out, err := exec.Command("osascript", "-e", script).Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			if exitErr.ExitCode() == 1 {
				return "", nil
			}
			return "", fmt.Errorf("dialog error: %s", strings.TrimSpace(string(exitErr.Stderr)))
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func init() {
	promptCmd.Flags().StringP("app", "a", "", "App tag (default: config app)")
	rootCmd.AddCommand(promptCmd)
}
