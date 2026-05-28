package cmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/theSatvik/medula/pkg/session"
)

var watchFlags struct {
	interval time.Duration
}

var watchCmd = &cobra.Command{
	Use:     "watch",
	Short:   "Show a live queue dashboard",
	GroupID: "main",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runLiveDashboard(watchFlags.interval)
	},
}

func runLiveDashboard(interval time.Duration) error {
	if interval <= 0 {
		interval = time.Second
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return watchQueueDashboard(ctx, os.Stdout, interval)
}

func watchQueueDashboard(ctx context.Context, out io.Writer, interval time.Duration) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		if err := renderQueueDashboard(out, time.Now(), true); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			fmt.Fprintln(out)
			return nil
		case <-ticker.C:
		}
	}
}

func renderQueueDashboard(out io.Writer, now time.Time, clear bool) error {
	if clear {
		fmt.Fprint(out, "\033[H\033[2J")
	}

	store, err := session.NewStore(session.DefaultDBPath())
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer store.Close()

	all, err := store.List("", "")
	if err != nil {
		return fmt.Errorf("list sessions: %w", err)
	}

	pidLabel := "stopped"
	if pid, ok, err := readPID(session.DefaultPIDPath()); err == nil && ok && processRunning(pid) {
		pidLabel = fmt.Sprintf("running pid=%d", pid)
	}

	counts := countSessions(all)
	fmt.Fprintf(out, "Medula Live Queue   %s   daemon: %s\n", now.Format("15:04:05"), pidLabel)
	fmt.Fprintln(out, "────────────────────────────────────────────────────────────────────────")
	fmt.Fprintf(out, "Total %d   Pending %d   Claimed %d   Waiting %d   Needs input %d   Done %d   Failed %d\n",
		len(all), counts.pending, counts.claimed, counts.rateLimited, counts.needsInput, counts.completed, counts.failed)
	fmt.Fprintln(out)

	pending := filterDashboardSessions(all, session.StatusPending, now)
	if len(pending) == 0 {
		fmt.Fprintln(out, "Pending messages")
		fmt.Fprintln(out, "  none")
	} else {
		fmt.Fprintf(out, "Pending messages (%d)\n", len(pending))
		printDashboardSessions(out, pending, now, 12)
	}

	active := filterDashboardSessions(all, "", now)
	if len(active) > 0 {
		fmt.Fprintln(out)
		fmt.Fprintln(out, "Active / waiting")
		printDashboardSessions(out, active, now, 8)
	}

	fmt.Fprintln(out)
	fmt.Fprintln(out, "Press Ctrl+C to leave the dashboard. Medula keeps running.")
	return nil
}

type dashboardCounts struct {
	pending     int
	claimed     int
	completed   int
	failed      int
	needsInput  int
	rateLimited int
}

func countSessions(sessions []*session.Session) dashboardCounts {
	var c dashboardCounts
	for _, s := range sessions {
		switch s.Status {
		case session.StatusPending:
			c.pending++
		case session.StatusClaimed:
			c.claimed++
		case session.StatusCompleted:
			c.completed++
		case session.StatusFailed:
			c.failed++
		case session.StatusNeedsInput:
			c.needsInput++
		case session.StatusRateLimited:
			c.rateLimited++
		}
	}
	return c
}

func filterDashboardSessions(sessions []*session.Session, status session.Status, now time.Time) []*session.Session {
	var filtered []*session.Session
	for _, s := range sessions {
		if status != "" {
			if s.Status != status {
				continue
			}
			filtered = append(filtered, s)
			continue
		}
		switch s.Status {
		case session.StatusClaimed, session.StatusNeedsInput, session.StatusRateLimited:
			filtered = append(filtered, s)
		case session.StatusPending:
			if s.NextRetryAt != nil && now.Before(*s.NextRetryAt) {
				filtered = append(filtered, s)
			}
		}
	}
	return filtered
}

func printDashboardSessions(out io.Writer, sessions []*session.Session, now time.Time, limit int) {
	if len(sessions) > limit {
		sessions = sessions[:limit]
	}
	for _, s := range sessions {
		appName := s.App
		if appName == "" {
			appName = "?"
		}
		wait := dashboardWaitLabel(s, now)
		detail := dashboardPrompt(s.Prompt, 52)
		if reason := dashboardReason(s); reason != "" {
			detail = detail + " | " + dashboardPrompt(reason, 42)
		}
		fmt.Fprintf(out, "  %s  %-6s  %-11s  %-10s  %-9s  %s\n",
			statusIcon(s), s.QID, statusLabel(s), appName, wait, detail)
	}
}

func dashboardWaitLabel(s *session.Session, now time.Time) string {
	if s.NextRetryAt == nil {
		return ""
	}
	remaining := s.NextRetryAt.Sub(now).Round(time.Second)
	if remaining <= 0 {
		return "ready"
	}
	return remaining.String()
}

func dashboardPrompt(prompt string, max int) string {
	flat := strings.Join(strings.Fields(prompt), " ")
	if len(flat) <= max {
		return flat
	}
	if max <= 3 {
		return flat[:max]
	}
	return flat[:max-3] + "..."
}

func dashboardReason(s *session.Session) string {
	if s.Error == "" {
		return ""
	}
	if s.Status == session.StatusRateLimited || s.NextRetryAt != nil || s.Status == session.StatusNeedsInput {
		return s.Error
	}
	return ""
}

func init() {
	watchCmd.Flags().DurationVarP(&watchFlags.interval, "interval", "i", time.Second, "Refresh interval")
	rootCmd.AddCommand(watchCmd)
}
