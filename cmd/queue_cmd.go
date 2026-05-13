package cmd

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/ai"
	"github.com/satvikshrivas/medula/pkg/config"
	"github.com/satvikshrivas/medula/pkg/queue"
)

var queueCmd = &cobra.Command{
	Use:   "queue",
	Short: "Manage the task queue",
}

var queueAddCmd = &cobra.Command{
	Use:   "add <prompt>",
	Short: "Add a task to the queue and run it (auto) or complete it immediately",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		priorityStr, _ := cmd.Flags().GetString("priority")
		providerName, _ := cmd.Flags().GetString("provider")
		immediate, _ := cmd.Flags().GetBool("now")

		var priority queue.Priority
		switch priorityStr {
		case "p0", "P0", "0":
			priority = queue.P0
		case "p1", "P1", "1":
			priority = queue.P1
		case "p2", "P2", "2":
			priority = queue.P2
		default:
			priority = queue.P1
		}

		if providerName == "" {
			providerName = "auto"
		}

		task := queue.NewTask(args[0], priority, providerName)

		if immediate {
			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			router := ai.NewRouter()
			for _, pc := range cfg.Providers {
				router.AddProvider(ai.NewProvider(pc))
			}

			var provider *ai.Provider
			if providerName == "auto" {
				provider = router.SelectProvider(task.Prompt)
			} else {
				provider = router.GetProvider(providerName)
			}

			if provider == nil {
				return fmt.Errorf("no available provider for task")
			}

			fmt.Printf("  Running on %s (%s)...\n", provider.Name(), provider.Config().Type)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()

			start := time.Now()
			resp, err := provider.Complete(ctx, task.Prompt)
			if err != nil {
				return fmt.Errorf("completion failed: %w", err)
			}

			task.Status = queue.StatusCompleted
			task.Result = &queue.TaskResult{
				Output:   resp.Content,
				Provider: provider.Name(),
				Model:    resp.Model,
				Usage: queue.TokenUsage{
					PromptTokens:     resp.Usage.PromptTokens,
					CompletionTokens: resp.Usage.CompletionTokens,
					TotalTokens:      resp.Usage.TotalTokens,
				},
				Duration: time.Since(start),
			}

			fmt.Printf("\n┌─ Result ─────────────────────────────────────\n")
			fmt.Printf("│ Task:    %s\n", task.ID[:8])
			fmt.Printf("│ Model:   %s\n", resp.Model)
			fmt.Printf("│ Tokens:  %d in / %d out\n", resp.Usage.PromptTokens, resp.Usage.CompletionTokens)
			fmt.Printf("└────────────────────────────────────────────────\n\n")
			fmt.Println(resp.Content)
		} else {
			fmt.Printf("  Queued task %s (priority: %s, provider: %s)\n", task.ID[:8], priority, providerName)
		}

		return nil
	},
}

var queueListCmd = &cobra.Command{
	Use:   "list",
	Short: "List tasks in the queue",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("  (Queue list: use 'medula start' to run the daemon and process tasks)")
		fmt.Println("  Tasks can be added with 'medula queue add <prompt>'")
		return nil
	},
}

func init() {
	queueCmd.AddCommand(queueAddCmd)
	queueCmd.AddCommand(queueListCmd)

	queueAddCmd.Flags().StringP("priority", "p", "p1", "Priority: p0, p1, p2")
	queueAddCmd.Flags().String("provider", "", "AI provider name (default: auto-select)")
	queueAddCmd.Flags().Bool("now", false, "Run immediately instead of queuing")

	rootCmd.AddCommand(queueCmd)
}
