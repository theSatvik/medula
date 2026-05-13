package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/session"
)

var cleanCmd = &cobra.Command{
	Use:     "clean",
	Short:   "Wipe all sessions from the queue",
	GroupID: "lifecycle",
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open session store: %w", err)
		}
		defer store.Close()

		if err := store.Clean(); err != nil {
			return fmt.Errorf("clean: %w", err)
		}
		fmt.Println("✓ Queue cleared")
		return nil
	},
}

func init() {
	rootCmd.AddCommand(cleanCmd)
}
