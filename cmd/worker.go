package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/app"
	"github.com/satvikshrivas/medula/pkg/session"
	"github.com/satvikshrivas/medula/pkg/worker"
)

var workerCmd = &cobra.Command{
	Use:     "worker",
	Short:   "Manage desktop app workers",
	GroupID: "sessions",
}

var workerStartCmd = &cobra.Command{
	Use:   "start --app <name>",
	Short: "Start a worker for a specific desktop app",
	RunE: func(cmd *cobra.Command, args []string) error {
		appName, _ := cmd.Flags().GetString("app")
		if appName == "" {
			return fmt.Errorf("--app is required (one of: %v)", app.List())
		}

		adapter := app.Get(appName)
		if adapter == nil {
			return fmt.Errorf("unknown app: %s (available: %v)", appName, app.List())
		}

		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open session store: %w", err)
		}
		defer store.Close()

		w := worker.New(appName, adapter, store)
		fmt.Printf("  Starting worker for %s...\n", appName)

		ctx, cancel := contextWithCancel()
		defer cancel()

		fmt.Println("  Worker running. Press Ctrl+C to stop.")
		w.Start(ctx)
		return nil
	},
}

var workerStopCmd = &cobra.Command{
	Use:   "stop --app <name>",
	Short: "Stop a running worker",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("  Use 'medula stop' to stop the daemon and all workers.")
		fmt.Println("  Individual worker stop requires the daemon to manage them.")
		return nil
	},
}

var workerStatusCmd = &cobra.Command{
	Use:   "status [--app <name>]",
	Short: "Show worker status",
	RunE: func(cmd *cobra.Command, args []string) error {
		appName, _ := cmd.Flags().GetString("app")
		adapter := app.Get(appName)
		if adapter == nil {
			return fmt.Errorf("unknown app: %s", appName)
		}

		ctx, cancel := contextWithCancel()
		defer cancel()
		status, err := adapter.Detect(ctx)
		if err != nil {
			return fmt.Errorf("detect: %w", err)
		}

		fmt.Printf("  %s:\n", appName)
		fmt.Printf("    Bundle:  %s\n", adapter.BundleID())
		fmt.Printf("    Status:  %s\n", status)
		fmt.Printf("    Inject:  %v\n", adapter.Capabilities().CanInject)
		return nil
	},
}

var workerListCmd = &cobra.Command{
	Use:   "list",
	Short: "List available app adapters",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("  Available desktop app adapters:")
		for _, name := range app.List() {
			adapter := app.Get(name)
			caps := adapter.Capabilities()
			fmt.Printf("    • %-12s  inject: %v  bundle: %s\n", name, caps.CanInject, adapter.BundleID())
		}
		return nil
	},
}

func init() {
	workerStartCmd.Flags().StringP("app", "a", "", "App name (claude, claudex, perplexity)")
	workerStatusCmd.Flags().StringP("app", "a", "", "App name")
	workerCmd.AddCommand(workerStartCmd)
	workerCmd.AddCommand(workerStopCmd)
	workerCmd.AddCommand(workerStatusCmd)
	workerCmd.AddCommand(workerListCmd)
	rootCmd.AddCommand(workerCmd)
}

func contextWithCancel() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		cancel()
	}()
	return ctx, cancel
}
