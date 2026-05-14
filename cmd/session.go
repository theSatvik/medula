package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/config"
	"github.com/satvikshrivas/medula/pkg/session"
)

const timeFormat = "2006-01-02 15:04:05"

var sessionCmd = &cobra.Command{
	Use:     "session",
	Short:   "Manage sessions",
	GroupID: "sessions",
}

var sessionCreateCmd = &cobra.Command{
	Use:   "create [prompt]",
	Short: "Create a new session with a prompt (reads stdin if no arg given)",
	Long: `Create a session. The prompt comes from:

  1. The first argument:  medula session create "refactor auth"
  2. Or stdin:            echo "refactor auth" | medula session create
                          cat task.txt | medula session create
                          pbpaste | medula session create

  Returns the 6-character QID on success.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		app, _ := cmd.Flags().GetString("app")
		if app == "" {
			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}
			app = cfg.App
		}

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
				return fmt.Errorf("no prompt provided — pass as argument or pipe to stdin")
			}
		}

		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open session store: %w", err)
		}
		defer store.Close()

		sess, err := store.Create(prompt, app)
		if err != nil {
			return fmt.Errorf("create session: %w", err)
		}
		fmt.Println(sess.QID)
		return nil
	},
}

var sessionNextCmd = &cobra.Command{
	Use:   "next",
	Short: "Claim the next pending session",
	RunE: func(cmd *cobra.Command, args []string) error {
		app, _ := cmd.Flags().GetString("app")

		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open session store: %w", err)
		}
		defer store.Close()

		sess, err := store.Next(app)
		if err != nil {
			return fmt.Errorf("next session: %w", err)
		}
		if sess == nil {
			return nil
		}
		fmt.Printf("%s\t%s\t%s\n", sess.QID, sess.App, sess.Prompt)
		return nil
	},
}

var sessionCompleteCmd = &cobra.Command{
	Use:   "complete <qid>",
	Short: "Mark a session as completed",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		result, _ := cmd.Flags().GetString("result")

		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open session store: %w", err)
		}
		defer store.Close()

		sess, err := store.Complete(args[0], result)
		if err != nil {
			return fmt.Errorf("complete session: %w", err)
		}
		fmt.Printf("✓ %s completed\n", sess.QID)
		return nil
	},
}

var sessionFailCmd = &cobra.Command{
	Use:   "fail <qid>",
	Short: "Mark a session as failed",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		errorMsg, _ := cmd.Flags().GetString("error")

		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open session store: %w", err)
		}
		defer store.Close()

		sess, err := store.Fail(args[0], errorMsg)
		if err != nil {
			return fmt.Errorf("fail session: %w", err)
		}
		fmt.Printf("✗ %s failed\n", sess.QID)
		return nil
	},
}

var sessionRetryCmd = &cobra.Command{
	Use:   "retry <qid>",
	Short: "Mark a session for retry with exponential backoff",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open session store: %w", err)
		}
		defer store.Close()

		sess, err := store.Retry(args[0])
		if err != nil {
			return fmt.Errorf("retry session: %w", err)
		}
		fmt.Printf("↻ %s retry #%d\n", sess.QID, sess.RetryCount)
		return nil
	},
}

var sessionListCmd = &cobra.Command{
	Use:   "list",
	Short: "List sessions",
	RunE: func(cmd *cobra.Command, args []string) error {
		app, _ := cmd.Flags().GetString("app")
		statusStr, _ := cmd.Flags().GetString("status")

		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open session store: %w", err)
		}
		defer store.Close()

		sessions, err := store.List(app, session.Status(statusStr))
		if err != nil {
			return fmt.Errorf("list sessions: %w", err)
		}
		for _, s := range sessions {
			status := string(s.Status)
			if s.NextRetryAt != nil && s.Status == session.StatusPending {
				status = "backoff"
			}
			fmt.Printf("%s\t%s\t%s\t%s\n", s.QID, status, s.App, s.Prompt)
		}
		return nil
	},
}

var sessionShowCmd = &cobra.Command{
	Use:   "show <qid>",
	Short: "Show session details",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open session store: %w", err)
		}
		defer store.Close()

		sess, err := store.Get(args[0])
		if err != nil {
			return fmt.Errorf("get session: %w", err)
		}
		fmt.Printf("QID:      %s\n", sess.QID)
		fmt.Printf("Prompt:   %s\n", sess.Prompt)
		fmt.Printf("App:      %s\n", sess.App)
		fmt.Printf("Status:   %s\n", sess.Status)
		fmt.Printf("Created:  %s\n", sess.CreatedAt.Format(timeFormat))
		if sess.ClaimedAt != nil {
			fmt.Printf("Claimed:  %s\n", sess.ClaimedAt.Format(timeFormat))
		}
		if sess.CompletedAt != nil {
			fmt.Printf("Done:     %s\n", sess.CompletedAt.Format(timeFormat))
		}
		if sess.Result != "" {
			fmt.Printf("Result:   %s\n", sess.Result)
		}
		if sess.Error != "" {
			fmt.Printf("Error:    %s\n", sess.Error)
		}
		if sess.RetryCount > 0 {
			fmt.Printf("Retries:  %d\n", sess.RetryCount)
		}
		return nil
	},
}

func init() {
	sessionCreateCmd.Flags().StringP("app", "a", "", "Assistant app name (defaults to config)")
	sessionNextCmd.Flags().StringP("app", "a", "", "Filter by app")
	sessionListCmd.Flags().StringP("app", "a", "", "Filter by app")
	sessionListCmd.Flags().StringP("status", "s", "", "Filter by status (pending, claimed, completed, failed)")
	sessionCompleteCmd.Flags().StringP("result", "r", "", "Completion result")
	sessionFailCmd.Flags().StringP("error", "e", "", "Error message")

	sessionCmd.AddCommand(sessionCreateCmd)
	sessionCmd.AddCommand(sessionNextCmd)
	sessionCmd.AddCommand(sessionCompleteCmd)
	sessionCmd.AddCommand(sessionFailCmd)
	sessionCmd.AddCommand(sessionRetryCmd)
	sessionCmd.AddCommand(sessionListCmd)
	sessionCmd.AddCommand(sessionShowCmd)

	rootCmd.AddCommand(sessionCmd)
}
