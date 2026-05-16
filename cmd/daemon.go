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

func quickCount() int {
	if s, err := session.NewStore(session.DefaultDBPath()); err == nil {
		defer s.Close()
		n, _ := s.Count()
		return n
	}
	return 0
}

func daemonRun(cmd *cobra.Command, args []string) error {
	initFileLogging()
	log.Println("daemon starting")

	home, _ := os.UserHomeDir()
	os.MkdirAll(filepath.Join(home, ".config", "medula"), 0755)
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
	if startFlags.proxyPort > 0 {
		rlStore := proxy.NewStore()
		var err error
		proxyServer, err = proxy.NewProxy(rlStore, startFlags.proxyPort)
		if err != nil {
			fmt.Printf("  ⚠ proxy: %v\n", err)
		} else {
			go proxyServer.Start()
			fmt.Printf("  • Proxy on 127.0.0.1:%d\n", startFlags.proxyPort)
		}
	}

	pool := worker.NewPool()
	pool.DefaultCooldown = startFlags.cooldown
	pool.DefaultResponseWait = startFlags.responseWait
	pool.DefaultPromptPrefix = startFlags.promptPrefix
	pool.DefaultMaxQRetries = 2

	targets := startFlags.workers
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
	fmt.Println("\n✓ Medula running.")

	for {
		select {
		case s := <-sigCh:
			if s == syscall.SIGUSR1 {
				log.Println("received wake signal")
				continue
			}
			log.Println("daemon shutting down")
			if proxyServer != nil {
				proxyServer.Stop()
			}
			pool.StopAll()
			kpr.Stop()
			log.Println("daemon stopped")
			return nil
		case <-healthTicker.C:
			report, _ := health.Check()
			if !report.IsHealthy {
				for _, issue := range report.Issues {
					log.Printf("⚠ %s", issue)
				}
			}
		}
	}
}

var daemonCmd = &cobra.Command{
	Use:    "daemon",
	Short:  "Internal: background daemon process",
	Hidden: true,
	RunE:   daemonRun,
}

func init() {
	daemonCmd.Flags().StringSliceVarP(&startFlags.workers, "worker", "w", nil, "")
	daemonCmd.Flags().DurationVarP(&startFlags.cooldown, "cooldown", "C", 15*time.Second, "")
	daemonCmd.Flags().DurationVarP(&startFlags.responseWait, "response-time", "R", 30*time.Second, "")
	daemonCmd.Flags().StringVarP(&startFlags.promptPrefix, "prompt-prefix", "P", "", "")
	daemonCmd.Flags().IntVarP(&startFlags.proxyPort, "proxy", "", 0, "")
	daemonCmd.Flags().BoolVarP(&startFlags.foreground, "foreground", "F", false, "")
	rootCmd.AddCommand(daemonCmd)
}
