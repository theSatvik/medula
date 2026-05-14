package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/config"
	"github.com/satvikshrivas/medula/pkg/session"
)

var configCmd = &cobra.Command{
	Use:     "config",
	Short:   "View configuration",
	GroupID: "config",
}

var configShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Show configuration path",
	RunE: func(cmd *cobra.Command, args []string) error {
		config.Load()
		fmt.Printf("Config dir:  %s\n", config.Dir())
		fmt.Printf("DB path:     %s\n", session.DefaultDBPath())
		return nil
	},
}

func init() {
	configCmd.AddCommand(configShowCmd)
	rootCmd.AddCommand(configCmd)
}
