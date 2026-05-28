package cmd

import (
	"strings"
	"testing"
	"time"

	"github.com/theSatvik/medula/pkg/session"
)

func TestCountSessions(t *testing.T) {
	counts := countSessions([]*session.Session{
		{Status: session.StatusPending},
		{Status: session.StatusPending},
		{Status: session.StatusClaimed},
		{Status: session.StatusRateLimited},
		{Status: session.StatusNeedsInput},
		{Status: session.StatusCompleted},
		{Status: session.StatusFailed},
	})

	if counts.pending != 2 || counts.claimed != 1 || counts.rateLimited != 1 ||
		counts.needsInput != 1 || counts.completed != 1 || counts.failed != 1 {
		t.Fatalf("counts = %#v", counts)
	}
}

func TestDashboardPromptFlattensAndTruncates(t *testing.T) {
	got := dashboardPrompt("first line\nsecond\tline with   spaces", 24)
	if strings.ContainsAny(got, "\n\t") {
		t.Fatalf("dashboardPrompt() = %q, want flattened text", got)
	}
	if len(got) > 24 {
		t.Fatalf("len(dashboardPrompt()) = %d, want <= 24", len(got))
	}
	if !strings.HasSuffix(got, "...") {
		t.Fatalf("dashboardPrompt() = %q, want ellipsis", got)
	}
}

func TestDashboardReasonShowsBackoffAndRateLimitErrors(t *testing.T) {
	pendingWithBackoff := &session.Session{
		Status:      session.StatusPending,
		Error:       "retry backoff: ui scan fallback",
		NextRetryAt: ptrTime(time.Now()),
	}
	if got := dashboardReason(pendingWithBackoff); !strings.Contains(got, "ui scan fallback") {
		t.Fatalf("dashboardReason(backoff) = %q", got)
	}

	plainPending := &session.Session{Status: session.StatusPending, Error: "hidden"}
	if got := dashboardReason(plainPending); got != "" {
		t.Fatalf("dashboardReason(plain pending) = %q, want empty", got)
	}
}

func ptrTime(t time.Time) *time.Time {
	return &t
}
