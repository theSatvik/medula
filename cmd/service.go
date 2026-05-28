package cmd

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"
	svc "github.com/theSatvik/medula/pkg/service"
	"github.com/theSatvik/medula/pkg/worker"
)

var serviceFlags struct {
	workers      []string
	cooldown     time.Duration
	responseWait time.Duration
	promptPrefix string
	proxyPort    int
}

var serviceCmd = &cobra.Command{
	Use:     "service",
	Short:   "Manage the user launchd service",
	GroupID: "admin",
	Hidden:  true,
}

var serviceInstallCmd = &cobra.Command{
	Use:   "install",
	Short: "Install Medula as a user launchd service",
	RunE: func(cmd *cobra.Command, args []string) error {
		bin, err := medulaExecutablePath()
		if err != nil {
			return fmt.Errorf("find binary: %w", err)
		}
		cfg := svc.Config{
			BinaryPath:   bin,
			Workers:      serviceFlags.workers,
			Cooldown:     serviceFlags.cooldown,
			ResponseWait: serviceFlags.responseWait,
			PromptPrefix: serviceFlags.promptPrefix,
			ProxyPort:    serviceFlags.proxyPort,
		}
		if err := svc.Install(cfg); err != nil {
			return fmt.Errorf("install service: %w", err)
		}
		fmt.Printf("✓ Installed %s\n", svc.LaunchAgentPath())
		fmt.Println("  Start it with: medula service start")
		return nil
	},
}

var serviceUninstallCmd = &cobra.Command{
	Use:   "uninstall",
	Short: "Uninstall the user launchd service",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := svc.Uninstall(); err != nil {
			return fmt.Errorf("uninstall service: %w", err)
		}
		fmt.Println("✓ Service uninstalled")
		return nil
	},
}

var serviceStartCmd = &cobra.Command{
	Use:   "start",
	Short: "Start the installed launchd service",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := svc.Start(); err != nil {
			return fmt.Errorf("start service: %w", err)
		}
		fmt.Println("✓ Service started")
		return nil
	},
}

var serviceStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop the launchd service",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := svc.Stop(); err != nil {
			return fmt.Errorf("stop service: %w", err)
		}
		fmt.Println("✓ Service stopped")
		return nil
	},
}

var serviceStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show launchd service status",
	RunE: func(cmd *cobra.Command, args []string) error {
		status, err := svc.Inspect()
		if err != nil {
			return fmt.Errorf("inspect service: %w", err)
		}
		fmt.Printf("Label:     %s\n", status.Label)
		fmt.Printf("Plist:     %s\n", status.PlistPath)
		fmt.Printf("Installed: %t\n", status.Installed)
		fmt.Printf("Loaded:    %t\n", status.Loaded)
		if status.PID > 0 {
			fmt.Printf("PID:       %d\n", status.PID)
		}
		fmt.Printf("Logs:      %s\n", svc.LogPath())
		return nil
	},
}

func init() {
	serviceInstallCmd.Flags().StringSliceVarP(&serviceFlags.workers, "worker", "w", nil,
		"Workers to start (default: auto-detect installed apps)")
	serviceInstallCmd.Flags().DurationVarP(&serviceFlags.cooldown, "cooldown", "C", 15*time.Second,
		"Cooldown between jobs per worker")
	serviceInstallCmd.Flags().DurationVarP(&serviceFlags.responseWait, "response-time", "R", 30*time.Second,
		"Max time to wait for app response")
	serviceInstallCmd.Flags().StringVarP(&serviceFlags.promptPrefix, "prompt-prefix", "P", worker.DefaultPromptPrefix,
		"Instruction wrapper for every worker prompt (set to '' to disable)")
	serviceInstallCmd.Flags().IntVarP(&serviceFlags.proxyPort, "proxy", "", 0,
		"Start MITM proxy on port to intercept rate-limit headers")

	serviceCmd.AddCommand(serviceInstallCmd)
	serviceCmd.AddCommand(serviceUninstallCmd)
	serviceCmd.AddCommand(serviceStartCmd)
	serviceCmd.AddCommand(serviceStopCmd)
	serviceCmd.AddCommand(serviceStatusCmd)
	rootCmd.AddCommand(serviceCmd)
}
