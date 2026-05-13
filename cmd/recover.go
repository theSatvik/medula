package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/session"
)

var recoverCmd = &cobra.Command{
	Use:     "recover",
	Short:   "Reset orphaned claimed sessions to pending after a crash",
	GroupID: "lifecycle",
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open session store: %w", err)
		}
		defer store.Close()

		n, err := store.Recover()
		if err != nil {
			return fmt.Errorf("recover: %w", err)
		}
		fmt.Printf("✓ Recovered %d orphaned session(s)\n", n)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(recoverCmd)
}
