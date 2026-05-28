package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/theSatvik/medula/pkg/config"
	"github.com/theSatvik/medula/pkg/session"
)

var configCmd = &cobra.Command{
	Use:     "config",
	Short:   "View configuration",
	GroupID: "admin",
}

var configShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Show configuration",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}
		fmt.Printf("Config dir:  %s\n", config.Dir())
		fmt.Printf("DB path:     %s\n", session.DefaultDBPath())
		fmt.Printf("App:         %s\n", cfg.App)
		return nil
	},
}

var configSetCmd = &cobra.Command{
	Use:   "set app <name>",
	Short: "Set the default assistant app",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[0] != "app" {
			return fmt.Errorf("unknown config key %q", args[0])
		}
		if args[1] == "" {
			return fmt.Errorf("app name cannot be empty")
		}

		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}
		cfg.App = args[1]
		if err := cfg.Save(); err != nil {
			return fmt.Errorf("save config: %w", err)
		}
		fmt.Printf("App: %s\n", cfg.App)
		return nil
	},
}

func init() {
	configCmd.AddCommand(configShowCmd)
	configCmd.AddCommand(configSetCmd)
	rootCmd.AddCommand(configCmd)
}
