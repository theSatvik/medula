package cmd

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/health"
	"github.com/satvikshrivas/medula/pkg/session"
)

var statusCmd = &cobra.Command{
	Use:     "status",
	Short:   "Show daemon status, workers, and system health",
	GroupID: "lifecycle",
	RunE: func(cmd *cobra.Command, args []string) error {
		running, _ := hasProcess("medula daemon")
		if !running {
			running, _ = hasProcess("medula start")
		}
		caffeinate, _ := hasProcess("caffeinate")

		fmt.Println("── Medula Status ──")
		if running {
			fmt.Println("  Daemon:  ✓ running")
		} else {
			fmt.Println("  Daemon:  ✗ not running")
		}
		if caffeinate {
			fmt.Println("  Keeper:  ✓ active")
		} else {
			fmt.Println("  Keeper:  ✗ inactive")
		}

		store, err := session.NewStore(session.DefaultDBPath())
		if err == nil {
			total, _ := store.Count()
			paused, _ := store.ListPaused()
			store.Close()
			if total > 0 || len(paused) > 0 {
				fmt.Println()
				fmt.Printf("  Queue:   %d session(s)\n", total)
				if len(paused) > 0 {
					fmt.Printf("  Paused:  %s\n", strings.Join(paused, ", "))
				}
			}
		}

		fmt.Println("\n── System Health ──")
		report, err := health.Check()
		if err != nil {
			return fmt.Errorf("health check: %w", err)
		}
		fmt.Printf("  CPU:     %.1f%%\n", report.CPUUsage)
		fmt.Printf("  Memory:  %.1f%%\n", report.MemoryUsage)
		fmt.Printf("  Disk:    %.1f%%\n", report.DiskUsage)
		fmt.Printf("  Uptime:  %s\n", formatDuration(report.Uptime))
		if report.IsHealthy {
			fmt.Println("  Status:  ✓ healthy")
		} else {
			fmt.Println("  Status:  ⚠ issues")
			for _, issue := range report.Issues {
				fmt.Printf("    - %s\n", issue)
			}
		}
		return nil
	},
}

func hasProcess(name string) (bool, error) {
	out, err := exec.Command("pgrep", "-f", name).Output()
	if err != nil {
		return false, nil
	}
	return len(strings.TrimSpace(string(out))) > 0, nil
}

func init() {
	rootCmd.AddCommand(statusCmd)
}

func formatDuration(d time.Duration) string {
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, hours, mins)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	return fmt.Sprintf("%dm", mins)
}
