package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/theSatvik/medula/pkg/session"
	"github.com/theSatvik/medula/pkg/worker"
)

var startFlags struct {
	workers      []string
	cooldown     time.Duration
	responseWait time.Duration
	promptPrefix string
	proxyPort    int
	foreground   bool
	watch        bool
}

var startCmd = &cobra.Command{
	Use:     "start",
	Short:   "Start Medula in the background",
	GroupID: "main",
	RunE: func(cmd *cobra.Command, args []string) error {
		pidPath := session.DefaultPIDPath()
		if pid, ok, err := readPID(pidPath); err != nil {
			return err
		} else if ok {
			if processRunning(pid) {
				if err := ensureSetupBeforeStart(); err != nil {
					return err
				}
				fmt.Println("  Medula is already running.")
				if startFlags.watch {
					return runLiveDashboard(time.Second)
				}
				showQueueDashboard()
				return nil
			}
			os.Remove(pidPath)
		}

		if err := ensureSetupBeforeStart(); err != nil {
			return err
		}

		if startFlags.foreground {
			if startFlags.watch {
				return fmt.Errorf("--watch cannot be used with --foreground")
			}
			return daemonRun(cmd, args)
		}

		bin, err := os.Executable()
		if err != nil {
			return fmt.Errorf("find binary: %w", err)
		}

		daemonArgs := []string{"daemon"}
		for _, w := range startFlags.workers {
			daemonArgs = append(daemonArgs, "--worker", w)
		}
		daemonArgs = append(daemonArgs, "--cooldown", startFlags.cooldown.String())
		daemonArgs = append(daemonArgs, "--response-time", startFlags.responseWait.String())
		daemonArgs = append(daemonArgs, "--prompt-prefix", startFlags.promptPrefix)
		if startFlags.proxyPort > 0 {
			daemonArgs = append(daemonArgs, "--proxy", fmt.Sprintf("%d", startFlags.proxyPort))
		}

		daemon := exec.Command(bin, daemonArgs...)
		daemon.Stdout = nil
		daemon.Stderr = nil
		daemon.SysProcAttr = detachAttr()

		if err := daemon.Start(); err != nil {
			return fmt.Errorf("start daemon: %w", err)
		}

		if err := waitForDaemonReady(5 * time.Second); err != nil {
			return err
		}
		fmt.Println("  ✓ Medula started in background")
		if startFlags.watch {
			return runLiveDashboard(time.Second)
		}
		showQueueDashboard()
		return nil
	},
}

func showQueueDashboard() {
	store, err := session.NewStore(session.DefaultDBPath())
	if err != nil {
		return
	}
	defer store.Close()

	all, _ := store.List("", "")
	if len(all) == 0 {
		fmt.Println("  Queue is empty.")
		return
	}
	var pend, claim, comp, fail int
	for _, s := range all {
		switch s.Status {
		case session.StatusPending:
			pend++
		case session.StatusClaimed:
			claim++
		case session.StatusCompleted:
			comp++
		case session.StatusFailed:
			fail++
		}
	}
	fmt.Printf("  Queue: %d total (%d pending, %d claimed, %d done, %d failed)\n", len(all), pend, claim, comp, fail)
	next, _ := store.List("", session.StatusPending)
	if len(next) > 0 {
		fmt.Println("  Next:")
		n := next
		if len(n) > 3 {
			n = n[:3]
		}
		for _, s := range n {
			prompt := s.Prompt
			if len(prompt) > 60 {
				prompt = prompt[:57] + "..."
			}
			fmt.Printf("    %s  %s\n", s.QID, prompt)
		}
	}
}

func detachAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

func waitForDaemonReady(timeout time.Duration) error {
	return waitForDaemonReadyWithPaths(
		session.DefaultPIDPath(),
		session.DefaultKeeperPIDPath(),
		timeout,
		100*time.Millisecond,
		processRunning,
	)
}

func waitForDaemonReadyWithPaths(pidPath, keeperPath string, timeout, poll time.Duration, isRunning func(int) bool) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		daemonPID, hasDaemonPID, err := readPID(pidPath)
		if err != nil {
			lastErr = err
		} else if !hasDaemonPID {
			lastErr = fmt.Errorf("daemon pid file not ready")
		} else if !isRunning(daemonPID) {
			lastErr = fmt.Errorf("daemon pid %d is not running", daemonPID)
		} else {
			keeperPID, hasKeeperPID, err := readPID(keeperPath)
			if err != nil {
				lastErr = err
			} else if !hasKeeperPID {
				lastErr = fmt.Errorf("keeper pid file not ready")
			} else if !isRunning(keeperPID) {
				lastErr = fmt.Errorf("keeper pid %d is not running", keeperPID)
			} else {
				return nil
			}
		}
		time.Sleep(poll)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("unknown startup state")
	}
	return fmt.Errorf("daemon did not become ready within %s: %w; see ~/.config/medula/medula.log", timeout, lastErr)
}

func init() {
	startCmd.Flags().StringSliceVarP(&startFlags.workers, "worker", "w", nil,
		"Workers to start (default: auto-detect installed apps)")
	startCmd.Flags().DurationVarP(&startFlags.cooldown, "cooldown", "C", 15*time.Second,
		"Cooldown between jobs per worker")
	startCmd.Flags().DurationVarP(&startFlags.responseWait, "response-time", "R", 30*time.Second,
		"Max time to wait for app response")
	startCmd.Flags().StringVarP(&startFlags.promptPrefix, "prompt-prefix", "P", worker.DefaultPromptPrefix,
		"Instruction wrapper for every worker prompt (set to '' to disable)")
	startCmd.Flags().IntVarP(&startFlags.proxyPort, "proxy", "", 0,
		"Start MITM proxy on port to intercept rate-limit headers")
	startCmd.Flags().BoolVarP(&startFlags.foreground, "foreground", "F", false,
		"Run in foreground (default: background)")
	startCmd.Flags().BoolVarP(&startFlags.watch, "watch", "W", false,
		"Show a live queue dashboard after starting")
	rootCmd.AddCommand(startCmd)
}
