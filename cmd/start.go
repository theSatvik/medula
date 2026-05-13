package cmd

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/config"
	"github.com/satvikshrivas/medula/pkg/health"
	"github.com/satvikshrivas/medula/pkg/keeper"
	"github.com/satvikshrivas/medula/pkg/session"
)

var startCmd = &cobra.Command{
	Use:   "start",
	Short: "Start the Medula daemon",
	GroupID: "lifecycle",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("init session store: %w", err)
		}
		defer store.Close()

		kpr := keeper.New()
		if err := kpr.Start(); err != nil {
			return fmt.Errorf("start keeper: %w", err)
		}
		fmt.Println("  • Keeper active (system will stay awake)")

		healthTicker := time.NewTicker(60 * time.Second)
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

		fmt.Printf("  • App: %s\n", cfg.App)
		n, _ := store.Count()
		fmt.Printf("  • Sessions in queue: %d\n", n)
		fmt.Println("\n✓ Medula running. Press Ctrl+C to stop.")

		for {
			select {
			case <-sigCh:
				fmt.Println("\n  Shutting down...")
				kpr.Stop()
				store.Close()
				fmt.Println("✓ Medula stopped")
				return nil
			case <-healthTicker.C:
				report, err := health.Check()
				if err != nil {
					continue
				}
				if !report.IsHealthy {
					fmt.Println("  ⚠ Health issues:")
					for _, issue := range report.Issues {
						fmt.Printf("    - %s\n", issue)
					}
				}
				if n > 0 {
					fmt.Printf("  [queue: %d] CPU: %.1f%% Mem: %.1f%% Disk: %.1f%%\n",
						n, report.CPUUsage, report.MemoryUsage, report.DiskUsage)
				}
			}
		}
	},
}

func init() {
	rootCmd.AddCommand(startCmd)
}
