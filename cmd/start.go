package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/proxy"
	"github.com/satvikshrivas/medula/pkg/session"
)

var startFlags struct {
	workers      []string
	cooldown     time.Duration
	responseWait time.Duration
	promptPrefix string
	proxyPort    int
	foreground   bool
}

var startCmd = &cobra.Command{
	Use:   "start",
	Short: "Start Medula (auto-setup, daemon in background, show queue)",
	GroupID: "lifecycle",
	RunE: func(cmd *cobra.Command, args []string) error {
		home, _ := os.UserHomeDir()
		cfgDir := filepath.Join(home, ".config", "medula")
		isFirstRun := false
		if _, err := os.Stat(filepath.Join(home, ".skhdrc")); os.IsNotExist(err) {
			isFirstRun = true
		}
		if _, err := os.Stat(cfgDir); os.IsNotExist(err) {
			isFirstRun = true
		}

		if isFirstRun {
			fmt.Println("  First run — setting up Medula...")
			autoSetup()
		}

		pidPath := session.DefaultPIDPath()
		if data, _ := os.ReadFile(pidPath); len(data) > 0 {
			var pid int
			fmt.Sscanf(string(data), "%d", &pid)
			if proc, err := os.FindProcess(pid); err == nil && proc != nil {
				if err := proc.Signal(os.Signal(nil)); err == nil {
					fmt.Println("  Medula is already running.")
					showQueueDashboard()
					return nil
				}
			}
		}

		if startFlags.foreground {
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
		if startFlags.promptPrefix != "" {
			daemonArgs = append(daemonArgs, "--prompt-prefix", startFlags.promptPrefix)
		}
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

		time.Sleep(1 * time.Second)
		fmt.Println("  ✓ Medula started in background")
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

func autoSetup() {
	home, _ := os.UserHomeDir()
	os.MkdirAll(filepath.Join(home, ".config", "medula"), 0755)

	installService()
	bindHotkey()

	if _, err := exec.LookPath("skhd"); err != nil {
		exec.Command("brew", "install", "koekeishiya/formulae/skhd").Run()
	}
	medulaBin, _ := exec.LookPath("medula")
	if medulaBin == "" {
		medulaBin = home + "/go/bin/medula"
	}
	skhdrc := fmt.Sprintf("cmd + alt - m : %s capture\n", medulaBin)
	os.WriteFile(filepath.Join(home, ".skhdrc"), []byte(skhdrc), 0644)
	launchctl := filepath.Join(home, "Library", "LaunchAgents", "com.koekeishiya.skhd.plist")
	os.WriteFile(launchctl, []byte(skhdPlist()), 0644)
	exec.Command("launchctl", "load", launchctl).Run()

	checkPermissions()
	proxy.EnsureCA()
	fmt.Println("  ✓ Setup complete")
}

func skhdPlist() string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>com.koekeishiya.skhd</string>
    <key>ProgramArguments</key>
    <array>
        <string>/opt/homebrew/bin/skhd</string>
    </array>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <true/>
</dict>
</plist>`
}

func detachAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

func init() {
	startCmd.Flags().StringSliceVarP(&startFlags.workers, "worker", "w", nil,
		"Workers to start (default: auto-detect installed apps)")
	startCmd.Flags().DurationVarP(&startFlags.cooldown, "cooldown", "C", 15*time.Second,
		"Cooldown between jobs per worker")
	startCmd.Flags().DurationVarP(&startFlags.responseWait, "response-time", "R", 30*time.Second,
		"Max time to wait for app response")
	startCmd.Flags().StringVarP(&startFlags.promptPrefix, "prompt-prefix", "P",
		"IMPORTANT: Make all decisions yourself. Do NOT ask clarifying questions. Choose reasonable defaults and proceed.\n\n",
		"Prefix to prepend to every prompt (set to '' to disable)")
	startCmd.Flags().IntVarP(&startFlags.proxyPort, "proxy", "", 0,
		"Start MITM proxy on port to intercept rate-limit headers")
	startCmd.Flags().BoolVarP(&startFlags.foreground, "foreground", "F", false,
		"Run in foreground (default: background)")
	rootCmd.AddCommand(startCmd)
}
