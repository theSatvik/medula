package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var Version = "0.2.0"

var versionCmd = &cobra.Command{
	Use:     "version",
	Short:   "Print version",
	GroupID: "config",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Printf("Medula v%s\n", Version)
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
