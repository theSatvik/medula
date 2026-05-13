package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/config"
)

var cfgFile string

var rootCmd = &cobra.Command{
	Use:   "medula",
	Short: "Medula — AI-powered task runner that keeps your Mac awake",
	Long: `Medula keeps your Mac awake, manages a priority task queue,
routes tasks to AI providers (OpenAI, Anthropic, Ollama),
monitors system health, and handles rate limits gracefully.

  medula start     Start the daemon (keeper + queue + health)
  medula stop      Stop the daemon
  medula status    Show daemon status and health
  medula queue     Manage the task queue
  medula provider  Manage AI provider connections
  medula config    View and edit configuration`,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		if cmd.Use == "config" || cmd.Use == "version" {
			return nil
		}
		_, err := config.Load()
		return err
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&cfgFile, "config", "c", "", "config file (default ~/.config/medula/config.yaml)")
}
