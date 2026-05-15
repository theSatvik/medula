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
	"github.com/satvikshrivas/medula/pkg/proxy"
	"github.com/satvikshrivas/medula/pkg/session"
	"github.com/satvikshrivas/medula/pkg/worker"
)

func quickCount() int {
	if s, err := session.NewStore(session.DefaultDBPath()); err == nil {
		defer s.Close()
		n, _ := s.Count()
		return n
	}
	return 0
}

var (
	startWorkerApps    []string
	startCooldown      time.Duration
	startResponseWait  time.Duration
	startPromptPrefix  string
	startProxyPort     int
)

var startCmd = &cobra.Command{
	Use:     "start",
	Short:   "Start the Medula daemon (keeper + workers + health)",
	GroupID: "lifecycle",
	RunE: func(cmd *cobra.Command, args []string) error {
		initFileLogging()
		log.Println("daemon starting")

		os.WriteFile(session.DefaultPIDPath(), []byte(fmt.Sprintf("%d", os.Getpid())), 0644)
		defer os.Remove(session.DefaultPIDPath())

		func() {
			if s, err := session.NewStore(session.DefaultDBPath()); err == nil {
				n, _ := s.Recover()
				if n > 0 {
					fmt.Printf("  • Recovered %d orphaned session(s)\n", n)
				}
				s.Close()
			}
		}()

		kpr := keeper.New()
		if err := kpr.Start(); err != nil {
			return fmt.Errorf("start keeper: %w", err)
		}
		fmt.Println("  • Keeper active (system will stay awake)")

		var proxyServer *proxy.Proxy
		if startProxyPort > 0 {
			rlStore := proxy.NewStore()
			var err error
			proxyServer, err = proxy.NewProxy(rlStore, startProxyPort)
			if err != nil {
				fmt.Printf("  ⚠ proxy: %v\n", err)
			} else {
				go proxyServer.Start()
				fmt.Printf("  • Proxy on 127.0.0.1:%d\n", startProxyPort)
				fmt.Printf("  • Set HTTPS_PROXY=http://127.0.0.1:%d in your AI apps\n", startProxyPort)
			}
		}

		pool := worker.NewPool()
		pool.DefaultCooldown = startCooldown
		pool.DefaultResponseWait = startResponseWait
		pool.DefaultMaxQRetries = 2
		pool.DefaultPromptPrefix = startPromptPrefix

		targets := startWorkerApps
		if len(targets) == 0 {
			targets = app.List()
		}
		for _, name := range targets {
			if a := app.Get(name); a != nil {
				if err := pool.Start(name); err != nil {
					fmt.Printf("  ⚠ worker %s: %v\n", name, err)
				} else {
					fmt.Printf("  • Worker started: %s\n", name)
				}
			}
		}

		n := quickCount()
		healthTicker := time.NewTicker(60 * time.Second)
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM, syscall.SIGUSR1)

		fmt.Printf("  • Sessions in queue: %d\n", n)
		fmt.Println("\n✓ Medula running. Press Ctrl+C to stop.")

		for {
			select {
			case s := <-sigCh:
				if s == syscall.SIGUSR1 {
					log.Println("received wake signal")
					continue
				}
				fmt.Println("\n  Shutting down...")
				log.Println("daemon shutting down")
				if proxyServer != nil {
					proxyServer.Stop()
				}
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
				cur := quickCount()
				if workerLine != "" || cur > 0 {
					fmt.Printf("  [queue:%d%s] CPU: %.1f%% Mem: %.1f%%\n",
						cur, workerLine, report.CPUUsage, report.MemoryUsage)
				}
			}
		}
	},
}

func init() {
	startCmd.Flags().StringSliceVarP(&startWorkerApps, "worker", "w", nil,
		"Workers to start (default: auto-detect installed apps)")
	startCmd.Flags().DurationVarP(&startCooldown, "cooldown", "C", 15*time.Second,
		"Cooldown between jobs per worker (e.g. 15s, 30s, 1m)")
	startCmd.Flags().DurationVarP(&startResponseWait, "response-time", "R", 30*time.Second,
		"Max time to wait for app response before marking complete (e.g. 30s, 1m, 2m)")
	startCmd.Flags().StringVarP(&startPromptPrefix, "prompt-prefix", "P",
		"IMPORTANT: Make all decisions yourself. Do NOT ask clarifying questions. Choose reasonable defaults and proceed.\n\n",
		"Prefix to prepend to every prompt (set to '' to disable)")
	startCmd.Flags().IntVarP(&startProxyPort, "proxy", "", 0,
		"Start MITM proxy on port to intercept rate-limit headers from AI APIs")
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
