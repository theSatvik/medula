package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/ai"
	"github.com/satvikshrivas/medula/pkg/config"
	"github.com/satvikshrivas/medula/pkg/health"
	"github.com/satvikshrivas/medula/pkg/keeper"
	"github.com/satvikshrivas/medula/pkg/queue"
)

var startCmd = &cobra.Command{
	Use:   "start",
	Short: "Start the Medula daemon",
	Long: `Starts the keeper (keeps Mac awake), task queue workers,
AI provider router, and health monitor.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		router := ai.NewRouter()
		for _, pc := range cfg.Providers {
			router.AddProvider(ai.NewProvider(pc))
		}

		kpr := keeper.New()

		taskHandler := func(ctx context.Context, task *queue.Task) (*queue.TaskResult, error) {
			var provider *ai.Provider
			if task.Provider == "auto" || task.Provider == "" {
				provider = router.SelectProvider(task.Prompt)
			} else {
				provider = router.GetProvider(task.Provider)
			}

			if provider == nil {
				return nil, fmt.Errorf("no available AI provider for task %s", task.ID)
			}

			resp, err := provider.Complete(ctx, task.Prompt)
			if err != nil {
				return nil, fmt.Errorf("AI completion: %w", err)
			}

			return &queue.TaskResult{
				Output:   resp.Content,
				Provider: provider.Name(),
				Model:    resp.Model,
				Usage: queue.TokenUsage{
					PromptTokens:     resp.Usage.PromptTokens,
					CompletionTokens: resp.Usage.CompletionTokens,
					TotalTokens:      resp.Usage.TotalTokens,
				},
			}, nil
		}

		q := queue.New(cfg.Queue.MaxConcurrent, taskHandler)

		if cfg.Keeper.Enabled {
			fmt.Println("  • Starting keeper (system will stay awake)")
			if err := kpr.Start(cfg.Keeper.Reason); err != nil {
				return fmt.Errorf("start keeper: %w", err)
			}
		}

		workerCount := cfg.Queue.MaxConcurrent
		if workerCount < 1 {
			workerCount = 1
		}
		wp := queue.NewWorkerPool(q)
		wp.Start(workerCount)
		fmt.Printf("  • Started %d queue worker(s)\n", workerCount)

		fmt.Println("  • Health monitor active")
		healthTicker := time.NewTicker(time.Duration(cfg.Health.IntervalSeconds) * time.Second)

		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

		providers := router.Providers()
		if len(providers) > 0 {
			fmt.Println("  • Registered providers:")
			for _, p := range providers {
				fmt.Printf("    - %s (%s)\n", p.Name(), p.Config().Type)
			}
		} else {
			fmt.Println("  • No AI providers configured (add with 'medula provider add')")
		}

		fmt.Println("\n✓ Medula running. Press Ctrl+C to stop.")

		for {
			select {
			case <-sigCh:
				fmt.Println("\n  Shutting down...")
				wp.Stop()
				kpr.Stop()
				fmt.Println("✓ Medula stopped")
				return nil

			case <-healthTicker.C:
				report, err := health.Check()
				if err != nil {
					fmt.Printf("  ⚠ Health check error: %v\n", err)
					continue
				}
				if !report.IsHealthy {
					fmt.Println("  ⚠ System health issues detected:")
					for _, issue := range report.Issues {
						fmt.Printf("    - %s\n", issue)
					}
				}
				queueLen := q.Len()
				if queueLen > 0 {
					fmt.Printf("  [health] CPU: %.1f%% Mem: %.1f%% Disk: %.1f%% Queue: %d\n",
						report.CPUUsage, report.MemoryUsage, report.DiskUsage, queueLen)
				}
			}
		}
	},
}

func init() {
	rootCmd.AddCommand(startCmd)
}
