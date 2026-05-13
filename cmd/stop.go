package cmd

import (
	"fmt"
	"os/exec"

	"github.com/spf13/cobra"
)

var stopCmd = &cobra.Command{
	Use:     "stop",
	Short:   "Stop the Medula daemon",
	GroupID: "lifecycle",
	RunE: func(cmd *cobra.Command, args []string) error {
		exec.Command("pkill", "-f", "medula start").Run()
		exec.Command("pkill", "-f", "caffeinate").Run()
		fmt.Println("✓ Medula stopped")
		return nil
	},
}

func init() {
	rootCmd.AddCommand(stopCmd)
}
