package cmd

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/health"
)

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show Medula daemon status and system health",
	RunE: func(cmd *cobra.Command, args []string) error {
		hasCaffeinate, _ := hasProcess("caffeinate")
		hasMedula, _ := hasProcess("medula")

		fmt.Println("── Medula Status ──")
		if hasMedula {
			fmt.Println("  Daemon:  ✓ running")
		} else {
			fmt.Println("  Daemon:  ✗ not running")
		}

		if hasCaffeinate {
			fmt.Println("  Keeper:  ✓ active (system will stay awake)")
		} else {
			fmt.Println("  Keeper:  ✗ inactive")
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
			fmt.Println("  Status:  ⚠ issues detected")
			for _, issue := range report.Issues {
				fmt.Printf("    - %s\n", issue)
			}
		}

		return nil
	},
}

func hasProcess(name string) (bool, error) {
	cmd := exec.Command("pgrep", "-f", name)
	out, err := cmd.Output()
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
