package cmd

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/session"
)

var stopCmd = &cobra.Command{
	Use:     "stop",
	Short:   "Stop the Medula daemon",
	GroupID: "lifecycle",
	RunE: func(cmd *cobra.Command, args []string) error {
		pidPath := session.DefaultPIDPath()
		data, err := os.ReadFile(pidPath)
		if err != nil {
			exec.Command("pkill", "-f", "medula daemon").Run()
			exec.Command("pkill", "-f", "caffeinate").Run()
			fmt.Println("✓ Medula stopped")
			return nil
		}
		var pid int
		fmt.Sscanf(string(data), "%d", &pid)
		if proc, err := os.FindProcess(pid); err == nil {
			proc.Signal(os.Kill)
		}
		exec.Command("pkill", "-f", "caffeinate").Run()
		os.Remove(pidPath)
		fmt.Println("✓ Medula stopped")
		return nil
	},
}

func init() {
	rootCmd.AddCommand(stopCmd)
}
