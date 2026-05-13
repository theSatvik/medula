package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "medula",
	Short: "Medula — keeps your Mac awake and manages AI assistant sessions",
	Long: `Medula is a CLI daemon that prevents macOS sleep and manages a
persistent session queue for AI assistants (Codex, Claude Code,
Claude Desktop, Open Code, etc.).

  medula start           Start the daemon
  medula stop            Stop the daemon
  medula recover         Reset orphaned sessions after a crash
  medula clean           Wipe all sessions
  medula session         Manage sessions (create, next, complete, fail, retry)
  medula config          View and edit configuration
  medula status          Show daemon status and system health
  medula version         Print version`,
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
