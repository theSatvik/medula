package cmd

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/config"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "View and edit Medula configuration",
}

var configShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Show current configuration",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		showSecrets, _ := cmd.Flags().GetBool("secrets")

		fmt.Println("── Medula Configuration ──")
		fmt.Printf("  Config path: %s\n\n", config.ConfigPath())

		fmt.Println("  Keeper:")
		fmt.Printf("    Enabled: %t\n", cfg.Keeper.Enabled)
		fmt.Printf("    Reason:  %s\n", cfg.Keeper.Reason)

		fmt.Println("\n  Queue:")
		fmt.Printf("    Max workers: %d\n", cfg.Queue.MaxConcurrent)

		fmt.Println("\n  Health:")
		fmt.Printf("    Check interval: %ds\n", cfg.Health.IntervalSeconds)
		if cfg.Health.WebhookURL != "" {
			fmt.Printf("    Webhook:       %s\n", cfg.Health.WebhookURL)
		}

		fmt.Println("\n  Providers:")
		if len(cfg.Providers) == 0 {
			fmt.Println("    (none configured)")
		}
		for _, p := range cfg.Providers {
			keyDisplay := "***"
			if showSecrets {
				keyDisplay = p.APIKey
			} else if p.APIKey == "" {
				keyDisplay = "not set"
			}
			fmt.Printf("    • %s (%s, model: %s, key: %s)\n", p.Name, p.Type, p.Model, keyDisplay)
		}

		return nil
	},
}

var configEditCmd = &cobra.Command{
	Use:   "edit",
	Short: "Open config in default editor",
	RunE: func(cmd *cobra.Command, args []string) error {
		path := config.ConfigPath()
		editor := os.Getenv("EDITOR")
		if editor == "" {
			editor = "vim"
		}

		editCmd := exec.Command(editor, path)
		editCmd.Stdin = os.Stdin
		editCmd.Stdout = os.Stdout
		editCmd.Stderr = os.Stderr

		if err := editCmd.Run(); err != nil {
			return fmt.Errorf("open editor: %w", err)
		}

		return nil
	},
}

var configInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize default configuration",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg := config.DefaultConfig()
		if err := cfg.Save(); err != nil {
			return fmt.Errorf("save default config: %w", err)
		}
		fmt.Printf("✓ Default config created at %s\n", config.ConfigPath())
		return nil
	},
}

func init() {
	configCmd.AddCommand(configShowCmd)
	configCmd.AddCommand(configEditCmd)
	configCmd.AddCommand(configInitCmd)

	configShowCmd.Flags().Bool("secrets", false, "Show API keys in plaintext")

	rootCmd.AddCommand(configCmd)
}
