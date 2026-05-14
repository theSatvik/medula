package cmd

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/app"
	"github.com/satvikshrivas/medula/pkg/health"
	"github.com/satvikshrivas/medula/pkg/keeper"
	"github.com/satvikshrivas/medula/pkg/session"
	"github.com/satvikshrivas/medula/pkg/worker"
)

var (
	startWorkers  []string
	startCooldown time.Duration
)

var startCmd = &cobra.Command{
	Use:     "start",
	Short:   "Start the Medula daemon (keeper + workers + health)",
	GroupID: "lifecycle",
	RunE: func(cmd *cobra.Command, args []string) error {
		initFileLogging()
		log.Println("daemon starting")

		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("init session store: %w", err)
		}
		defer store.Close()

		recovered, _ := store.Recover()
		if recovered > 0 {
			fmt.Printf("  • Recovered %d orphaned session(s)\n", recovered)
		}

		kpr := keeper.New()
		if err := kpr.Start(); err != nil {
			return fmt.Errorf("start keeper: %w", err)
		}
		fmt.Println("  • Keeper active (system will stay awake)")

		pool := worker.NewPool(store)
		pool.DefaultCooldown = startCooldown
		for _, name := range startWorkers {
			if a := app.Get(name); a != nil {
				if err := pool.Start(name); err != nil {
					fmt.Printf("  ⚠ worker %s: %v\n", name, err)
				} else {
					fmt.Printf("  • Worker started: %s\n", name)
				}
			} else {
				fmt.Printf("  ⚠ Unknown app: %s (available: %v)\n", name, app.List())
			}
		}

		if len(startWorkers) == 0 {
			fmt.Println("  • No workers (add --worker claude to auto-process)")
		}

		n, _ := store.Count()
		healthTicker := time.NewTicker(60 * time.Second)
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

		fmt.Printf("  • Sessions in queue: %d\n", n)
		fmt.Println("\n✓ Medula running. Press Ctrl+C to stop.")

		for {
			select {
			case <-sigCh:
				fmt.Println("\n  Shutting down...")
				log.Println("daemon shutting down")
				pool.StopAll()
				kpr.Stop()
				fmt.Println("✓ Medula stopped")
				log.Println("daemon stopped")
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
				workers := pool.Summary()
				var workerLine string
				for _, w := range workers {
					workerLine += fmt.Sprintf(" %s:%s", w.App, w.State)
				}
				cur, _ := store.Count()
				if workerLine != "" || cur > 0 {
					fmt.Printf("  [queue:%d%s] CPU: %.1f%% Mem: %.1f%%\n",
						cur, workerLine, report.CPUUsage, report.MemoryUsage)
				}
			}
		}
	},
}

func init() {
	startCmd.Flags().StringSliceVarP(&startWorkers, "worker", "w", nil,
		"Workers to start (claude, claudex, perplexity). Repeat: -w claude -w perplexity")
	startCmd.Flags().DurationVarP(&startCooldown, "cooldown", "C", 30*time.Second,
		"Cooldown between jobs per worker (e.g. 30s, 1m)")
	rootCmd.AddCommand(startCmd)
}

func initFileLogging() {
	home, _ := os.UserHomeDir()
	logDir := filepath.Join(home, ".config", "medula")
	os.MkdirAll(logDir, 0755)
	logPath := filepath.Join(logDir, "medula.log")
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	log.SetOutput(f)
}
