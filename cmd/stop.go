package cmd

import (
	"fmt"
	"os"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/theSatvik/medula/pkg/session"
)

var stopCmd = &cobra.Command{
	Use:     "stop",
	Short:   "Stop the Medula daemon",
	GroupID: "main",
	RunE: func(cmd *cobra.Command, args []string) error {
		pidPath := session.DefaultPIDPath()
		pid, ok, err := readPID(pidPath)
		if err != nil {
			return err
		}
		if !ok {
			fmt.Println("Medula is not running")
			return nil
		}
		if !processRunning(pid) {
			os.Remove(pidPath)
			os.Remove(session.DefaultKeeperPIDPath())
			fmt.Println("Removed stale PID file")
			return nil
		}
		if err := signalProcess(pid, syscall.SIGTERM); err != nil {
			return err
		}
		if !waitForExit(pid, 5*time.Second) {
			return fmt.Errorf("daemon %d did not stop within 5s", pid)
		}
		os.Remove(pidPath)
		os.Remove(session.DefaultKeeperPIDPath())
		fmt.Println("✓ Medula stopped")
		return nil
	},
}

func init() {
	rootCmd.AddCommand(stopCmd)
}
