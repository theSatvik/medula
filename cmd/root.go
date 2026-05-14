package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/session"
)

var rootCmd = &cobra.Command{
	Use:   "medula",
	Short: "Medula — persistent session queue for AI assistants",
	Long: `Persistent session queue for AI assistants. Keeps your Mac awake.

  medula start [-w claude]     Start the daemon (keeper + workers + health)
  medula stop                  Stop the daemon
  medula setup                 One-time setup (hotkey, service)
  medula recover               Reset orphaned sessions after a crash
  medula clean                 Wipe all sessions
  medula                       Show queue summary`,

	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open session store: %w", err)
		}
		defer store.Close()

		all, _ := store.List("", "")
		var pending, claimed, completed, failed int
		for _, s := range all {
			switch s.Status {
			case session.StatusPending:
				pending++
			case session.StatusClaimed:
				claimed++
			case session.StatusCompleted:
				completed++
			case session.StatusFailed:
				failed++
			}
		}
		total := len(all)

		paused, _ := store.ListPaused()

		fmt.Printf("  Medula Queue  (%d total)\n", total)
		fmt.Printf("  ───────────────────────────\n")
		if total > 0 {
			var parts []string
			if pending > 0 {
				parts = append(parts, fmt.Sprintf("%d pending", pending))
			}
			if claimed > 0 {
				parts = append(parts, fmt.Sprintf("%d claimed", claimed))
			}
			if completed > 0 {
				parts = append(parts, fmt.Sprintf("%d done", completed))
			}
			if failed > 0 {
				parts = append(parts, fmt.Sprintf("%d failed", failed))
			}
			for i, p := range parts {
				if i > 0 {
					fmt.Print(" · ")
				}
				fmt.Print(p)
			}
			fmt.Println()

			if len(paused) > 0 {
				fmt.Printf("  ⏸ Paused: %s\n", strings.Join(paused, ", "))
			}

			next, _ := store.List("", session.StatusPending)
			if len(next) > 0 {
				fmt.Println()
				fmt.Println("  Next:")
				printSessionTable(next[:min(3, len(next))])
			}
		} else {
			fmt.Println("  Queue is empty.")
			fmt.Println("  Add a session: medula session create \"your prompt\"")
		}
		return nil
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.AddGroup(&cobra.Group{ID: "lifecycle", Title: "Lifecycle Commands"})
	rootCmd.AddGroup(&cobra.Group{ID: "sessions", Title: "Session Commands"})
	rootCmd.AddGroup(&cobra.Group{ID: "config", Title: "Configuration"})
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
