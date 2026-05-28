package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/theSatvik/medula/pkg/config"
	"github.com/theSatvik/medula/pkg/session"
)

var queueCmd = &cobra.Command{
	Use:     "queue",
	Short:   "Show queued work",
	GroupID: "main",
	RunE: func(cmd *cobra.Command, args []string) error {
		return queueListCmd.RunE(cmd, args)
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
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}
		sess, _, err := store.EnqueueNotify(prompt, cfg.App)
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
		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open store: %w", err)
		}
		defer store.Close()
		sess, err := store.Next("")
		if err != nil {
			return fmt.Errorf("next: %w", err)
		}
		if sess == nil {
			return nil
		}
		fmt.Printf("%s\t%s\n", sess.QID, sess.Prompt)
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
		statusStr, _ := cmd.Flags().GetString("status")
		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open store: %w", err)
		}
		defer store.Close()
		sessions, err := store.List("", session.Status(statusStr))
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
			appName := s.App
			if appName == "" {
				appName = "?"
			}
			extra := ""
			if s.NextRetryAt != nil && (s.Status == session.StatusRateLimited || (s.NextRetryAt != nil && s.Status == session.StatusPending)) {
				remaining := time.Until(*s.NextRetryAt).Round(time.Second)
				if remaining > 0 {
					extra = fmt.Sprintf(" ⏳%s", remaining)
				}
			}
			fmt.Printf("  %s  %s  %-6s%-12s  %-10s  %s\n", icon, s.QID, label, extra, appName, prompt)
		}
		return nil
	},
}

var queueShowCmd = &cobra.Command{
	Use:   "show <qid>",
	Short: "Show full session details",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open store: %w", err)
		}
		defer store.Close()
		sess, err := store.Get(args[0])
		if err != nil {
			return fmt.Errorf("get: %w", err)
		}
		icon := statusIcon(sess)
		label := statusLabel(sess)
		fmt.Printf("  %s  %s %s\n", icon, sess.QID, label)
		fmt.Printf("  ─────────────────────────────────────────\n")
		fmt.Printf("  App:      %s\n", sess.App)
		if sess.RetryCount > 0 {
			fmt.Printf("  Retries:  %d\n", sess.RetryCount)
		}
		if sess.NextRetryAt != nil {
			remaining := time.Until(*sess.NextRetryAt).Round(time.Second)
			fmt.Printf("  Retry:    %s (%s)\n", sess.NextRetryAt.Format("15:04:05"), remaining)
			if remaining <= 0 {
				fmt.Printf("  ⏳ Should be retrying now\n")
			}
		}
		fmt.Printf("  Created:  %s\n", sess.CreatedAt.Format("2006-01-02 15:04:05"))
		if sess.ClaimedAt != nil {
			fmt.Printf("  Claimed:  %s\n", sess.ClaimedAt.Format("15:04:05"))
		}
		if sess.CompletedAt != nil {
			fmt.Printf("  Done:     %s\n", sess.CompletedAt.Format("15:04:05"))
		}
		if sess.Error != "" {
			fmt.Printf("  Error:    %s\n", sess.Error)
		}
		fmt.Println()
		fmt.Println("  Prompt:")
		fmt.Println("  " + sess.Prompt)
		if sess.Result != "" {
			fmt.Println("\nResult:")
			fmt.Println(sess.Result)
		}
		return nil
	},
}

func init() {
	queuePauseCmd.Flags().StringP("app", "a", "", "App name (required)")
	queueResumeCmd.Flags().StringP("app", "a", "", "App name (required)")
	queueCmd.Flags().StringP("status", "s", "", "Filter by status")
	queueListCmd.Flags().StringP("status", "s", "", "Filter by status")
	queueDoneCmd.Flags().StringP("result", "r", "", "Completion result")
	queueFailCmd.Flags().StringP("error", "e", "", "Error message")

	queueAddCmd.Hidden = true
	queueDoneCmd.Hidden = true
	queueFailCmd.Hidden = true
	queueRetryCmd.Hidden = true
	queueNextCmd.Hidden = true
	queuePauseCmd.Hidden = true
	queueResumeCmd.Hidden = true

	queueCmd.AddCommand(queueAddCmd)
	queueCmd.AddCommand(queueDoneCmd)
	queueCmd.AddCommand(queueFailCmd)
	queueCmd.AddCommand(queueRetryCmd)
	queueCmd.AddCommand(queuePauseCmd)
	queueCmd.AddCommand(queueResumeCmd)
	queueCmd.AddCommand(queueNextCmd)
	queueCmd.AddCommand(queueListCmd)
	queueCmd.AddCommand(queueShowCmd)

	rootCmd.AddCommand(queueCmd)

	addCmd := *queueAddCmd
	addCmd.Use = "add [prompt]"
	addCmd.Aliases = []string{"enqueue"}
	addCmd.GroupID = "main"
	addCmd.Hidden = true
	rootCmd.AddCommand(&addCmd)

	nextCmd := *queueNextCmd
	nextCmd.Use = "next"
	nextCmd.GroupID = "main"
	nextCmd.Hidden = true
	rootCmd.AddCommand(&nextCmd)

	doneCmd := *queueDoneCmd
	doneCmd.Use = "done <qid>"
	doneCmd.Aliases = []string{"complete"}
	doneCmd.GroupID = "main"
	doneCmd.Hidden = true
	rootCmd.AddCommand(&doneCmd)

	failCmd := *queueFailCmd
	failCmd.Use = "fail <qid>"
	failCmd.GroupID = "main"
	failCmd.Hidden = true
	rootCmd.AddCommand(&failCmd)

	retryCmd := *queueRetryCmd
	retryCmd.Use = "retry <qid>"
	retryCmd.GroupID = "main"
	retryCmd.Hidden = true
	rootCmd.AddCommand(&retryCmd)

	listCmd := *queueListCmd
	listCmd.Use = "list"
	listCmd.Aliases = []string{"ls"}
	listCmd.GroupID = "main"
	listCmd.Hidden = true
	rootCmd.AddCommand(&listCmd)

	showCmd := *queueShowCmd
	showCmd.Use = "show <qid>"
	showCmd.GroupID = "main"
	showCmd.Hidden = true
	rootCmd.AddCommand(&showCmd)
}
