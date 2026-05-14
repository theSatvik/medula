package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/session"
)

var queueCmd = &cobra.Command{
	Use:     "queue",
	Short:   "Manage the session queue (aliases for session commands)",
	GroupID: "sessions",
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var queueAddCmd = &cobra.Command{
	Use:     "add [prompt]",
	Aliases: []string{"create", "enqueue"},
	Short:   "Add a session to the queue",
	Long: `Add a session. Prompt from argument or stdin.

  medula queue add "refactor auth"
  echo "task" | medula queue add`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		app, _ := cmd.Flags().GetString("app")
		var prompt string
		if len(args) > 0 && args[0] != "" {
			prompt = args[0]
		} else {
			data, err := io.ReadAll(os.Stdin)
			if err != nil {
				return fmt.Errorf("read stdin: %w", err)
			}
			prompt = strings.TrimSpace(string(data))
			if prompt == "" {
				return fmt.Errorf("no prompt provided")
			}
		}
		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open store: %w", err)
		}
		defer store.Close()
		sess, err := store.Create(prompt, app)
		if err != nil {
			return fmt.Errorf("create: %w", err)
		}
		fmt.Println(sess.QID)
		return nil
	},
}

var queueDoneCmd = &cobra.Command{
	Use:     "done <qid>",
	Aliases: []string{"complete"},
	Short:   "Mark a session completed",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		result, _ := cmd.Flags().GetString("result")
		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open store: %w", err)
		}
		defer store.Close()
		sess, err := store.Complete(args[0], result)
		if err != nil {
			return fmt.Errorf("complete: %w", err)
		}
		fmt.Printf("✓ %s done\n", sess.QID)
		return nil
	},
}

var queueFailCmd = &cobra.Command{
	Use:   "fail <qid>",
	Short: "Mark a session failed",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		errorMsg, _ := cmd.Flags().GetString("error")
		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open store: %w", err)
		}
		defer store.Close()
		sess, err := store.Fail(args[0], errorMsg)
		if err != nil {
			return fmt.Errorf("fail: %w", err)
		}
		fmt.Printf("✗ %s failed\n", sess.QID)
		return nil
	},
}

var queueRetryCmd = &cobra.Command{
	Use:   "retry <qid>",
	Short: "Schedule retry with exponential backoff",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open store: %w", err)
		}
		defer store.Close()
		sess, err := store.Retry(args[0])
		if err != nil {
			return fmt.Errorf("retry: %w", err)
		}
		fmt.Printf("↻ %s retry #%d\n", sess.QID, sess.RetryCount)
		return nil
	},
}

var queueNextCmd = &cobra.Command{
	Use:   "next",
	Short: "Claim the next pending session",
	RunE: func(cmd *cobra.Command, args []string) error {
		app, _ := cmd.Flags().GetString("app")
		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open store: %w", err)
		}
		defer store.Close()
		sess, err := store.Next(app)
		if err != nil {
			return fmt.Errorf("next: %w", err)
		}
		if sess == nil {
			return nil
		}
		fmt.Printf("%s\t%s\t%s\n", sess.QID, sess.App, sess.Prompt)
		return nil
	},
}

var queuePauseCmd = &cobra.Command{
	Use:   "pause --app <name>",
	Short: "Pause queue processing for a specific app",
	RunE: func(cmd *cobra.Command, args []string) error {
		app, _ := cmd.Flags().GetString("app")
		if app == "" {
			return fmt.Errorf("--app is required")
		}
		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open store: %w", err)
		}
		defer store.Close()
		if err := store.Pause(app); err != nil {
			return fmt.Errorf("pause: %w", err)
		}
		fmt.Printf("  ⏸ %s paused\n", app)
		return nil
	},
}

var queueResumeCmd = &cobra.Command{
	Use:   "resume --app <name>",
	Short: "Resume queue processing for a paused app",
	RunE: func(cmd *cobra.Command, args []string) error {
		app, _ := cmd.Flags().GetString("app")
		if app == "" {
			return fmt.Errorf("--app is required")
		}
		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open store: %w", err)
		}
		defer store.Close()
		if err := store.Resume(app); err != nil {
			return fmt.Errorf("resume: %w", err)
		}
		fmt.Printf("  ▶ %s resumed\n", app)
		return nil
	},
}

var queueListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List sessions",
	RunE: func(cmd *cobra.Command, args []string) error {
		app, _ := cmd.Flags().GetString("app")
		statusStr, _ := cmd.Flags().GetString("status")
		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open store: %w", err)
		}
		defer store.Close()
		sessions, err := store.List(app, session.Status(statusStr))
		if err != nil {
			return fmt.Errorf("list: %w", err)
		}
		if len(sessions) == 0 {
			fmt.Println("  Queue is empty.")
			return nil
		}
		for _, s := range sessions {
			prompt := s.Prompt
			if len(prompt) > 60 {
				prompt = prompt[:57] + "..."
			}
			icon := statusIcon(s)
			label := statusLabel(s)
			fmt.Printf("  %s  %s  %-6s  %-12s  %s\n", icon, s.QID, label, s.App, prompt)
		}
		return nil
	},
}

func init() {
	queueAddCmd.Flags().StringP("app", "a", "", "App tag")
	queueDoneCmd.Flags().StringP("result", "r", "", "Completion result")
	queueFailCmd.Flags().StringP("error", "e", "", "Error message")
	queuePauseCmd.Flags().StringP("app", "a", "", "App name (required)")
	queueResumeCmd.Flags().StringP("app", "a", "", "App name (required)")
	queueNextCmd.Flags().StringP("app", "a", "", "Filter by app")
	queueListCmd.Flags().StringP("app", "a", "", "Filter by app")
	queueListCmd.Flags().StringP("status", "s", "", "Filter by status")

	queueCmd.AddCommand(queueAddCmd)
	queueCmd.AddCommand(queueDoneCmd)
	queueCmd.AddCommand(queueFailCmd)
	queueCmd.AddCommand(queueRetryCmd)
	queueCmd.AddCommand(queuePauseCmd)
	queueCmd.AddCommand(queueResumeCmd)
	queueCmd.AddCommand(queueNextCmd)
	queueCmd.AddCommand(queueListCmd)

	rootCmd.AddCommand(queueCmd)
}
