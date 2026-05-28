package session

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"go.etcd.io/bbolt"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := NewStore(filepath.Join(t.TempDir(), "nested", "medula.db"))
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	})
	return store
}

func TestCreateNextCompleteLifecycle(t *testing.T) {
	store := newTestStore(t)

	created, err := store.Create("write tests", "codex")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if len(created.QID) != 6 {
		t.Fatalf("QID length = %d, want 6", len(created.QID))
	}

	otherApp, err := store.Next("claude")
	if err != nil {
		t.Fatalf("Next(other app) error = %v", err)
	}
	if otherApp != nil {
		t.Fatalf("Next(other app) = %v, want nil", otherApp)
	}

	claimed, err := store.Next("codex")
	if err != nil {
		t.Fatalf("Next(codex) error = %v", err)
	}
	if claimed == nil {
		t.Fatal("Next(codex) = nil, want session")
	}
	if claimed.Status != StatusClaimed {
		t.Fatalf("claimed status = %s, want claimed", claimed.Status)
	}
	if claimed.ClaimedAt == nil {
		t.Fatal("ClaimedAt = nil, want timestamp")
	}

	completed, err := store.Complete(claimed.QID, "done")
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if completed.Status != StatusCompleted {
		t.Fatalf("completed status = %s, want completed", completed.Status)
	}
	if completed.Result != "done" {
		t.Fatalf("result = %q, want done", completed.Result)
	}
}

func TestNextClaimsOldestPendingSession(t *testing.T) {
	store := newTestStore(t)

	first, err := store.Create("first", "codex")
	if err != nil {
		t.Fatalf("Create(first) error = %v", err)
	}
	time.Sleep(time.Millisecond)
	if _, err := store.Create("second", "codex"); err != nil {
		t.Fatalf("Create(second) error = %v", err)
	}

	claimed, err := store.Next("codex")
	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	if claimed == nil {
		t.Fatal("Next() = nil, want first session")
	}
	if claimed.QID != first.QID {
		t.Fatalf("claimed QID = %s, want %s", claimed.QID, first.QID)
	}
}

func TestListOrdersSessionsByCreatedAt(t *testing.T) {
	store := newTestStore(t)

	first, err := store.Create("first", "codex")
	if err != nil {
		t.Fatalf("Create(first) error = %v", err)
	}
	time.Sleep(time.Millisecond)
	second, err := store.Create("second", "codex")
	if err != nil {
		t.Fatalf("Create(second) error = %v", err)
	}

	sessions, err := store.List("codex", StatusPending)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(sessions) != 2 {
		t.Fatalf("len(sessions) = %d, want 2", len(sessions))
	}
	if sessions[0].QID != first.QID || sessions[1].QID != second.QID {
		t.Fatalf("list order = [%s %s], want [%s %s]", sessions[0].QID, sessions[1].QID, first.QID, second.QID)
	}
}

func TestListOrdersBackoffSessionsByReadyTime(t *testing.T) {
	store := newTestStore(t)

	first, err := store.Create("retry later", "codex")
	if err != nil {
		t.Fatalf("Create(first) error = %v", err)
	}
	if _, err := store.Next("codex"); err != nil {
		t.Fatalf("Next(first) error = %v", err)
	}
	if _, err := store.Fail(first.QID, "temporary"); err != nil {
		t.Fatalf("Fail(first) error = %v", err)
	}
	if _, err := store.Retry(first.QID); err != nil {
		t.Fatalf("Retry(first) error = %v", err)
	}
	second, err := store.Create("ready now", "codex")
	if err != nil {
		t.Fatalf("Create(second) error = %v", err)
	}

	sessions, err := store.List("codex", StatusPending)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(sessions) != 2 {
		t.Fatalf("len(sessions) = %d, want 2", len(sessions))
	}
	if sessions[0].QID != second.QID || sessions[1].QID != first.QID {
		t.Fatalf("list order = [%s %s], want ready session %s before backoff %s", sessions[0].QID, sessions[1].QID, second.QID, first.QID)
	}
}

func TestRetryAppliesBackoffAndSkipsNext(t *testing.T) {
	store := newTestStore(t)

	created, err := store.Create("retry me", "codex")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	claimed, err := store.Next("codex")
	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	if _, err := store.Fail(claimed.QID, "temporary"); err != nil {
		t.Fatalf("Fail() error = %v", err)
	}
	retried, err := store.Retry(created.QID)
	if err != nil {
		t.Fatalf("Retry() error = %v", err)
	}
	if retried.Status != StatusPending {
		t.Fatalf("retried status = %s, want pending", retried.Status)
	}
	if retried.RetryCount != 1 {
		t.Fatalf("retry count = %d, want 1", retried.RetryCount)
	}
	if retried.NextRetryAt == nil || !retried.NextRetryAt.After(time.Now()) {
		t.Fatalf("NextRetryAt = %v, want future timestamp", retried.NextRetryAt)
	}

	next, err := store.Next("codex")
	if err != nil {
		t.Fatalf("Next() after retry error = %v", err)
	}
	if next != nil {
		t.Fatalf("Next() after retry = %v, want nil during backoff", next)
	}
}

func TestRetryWithErrorPreservesReason(t *testing.T) {
	store := newTestStore(t)

	created, err := store.Create("retry with reason", "codex")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if _, err := store.Next("codex"); err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	retried, err := store.RetryWithError(created.QID, "retry backoff: ui scan fallback")
	if err != nil {
		t.Fatalf("RetryWithError() error = %v", err)
	}
	if retried.Error != "retry backoff: ui scan fallback" {
		t.Fatalf("Error = %q, want retry reason", retried.Error)
	}
}

func TestRecoverResetsClaimedSessions(t *testing.T) {
	store := newTestStore(t)

	created, err := store.Create("recover me", "codex")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if _, err := store.Next("codex"); err != nil {
		t.Fatalf("Next() error = %v", err)
	}

	recovered, err := store.Recover()
	if err != nil {
		t.Fatalf("Recover() error = %v", err)
	}
	if recovered != 1 {
		t.Fatalf("recovered = %d, want 1", recovered)
	}

	next, err := store.Next("codex")
	if err != nil {
		t.Fatalf("Next() after recover error = %v", err)
	}
	if next == nil || next.QID != created.QID {
		t.Fatalf("Next() after recover = %v, want %s", next, created.QID)
	}
}

func TestCleanRemovesSessions(t *testing.T) {
	store := newTestStore(t)

	if _, err := store.Create("clean me", "codex"); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := store.Clean(); err != nil {
		t.Fatalf("Clean() error = %v", err)
	}
	count, err := store.Count()
	if err != nil {
		t.Fatalf("Count() error = %v", err)
	}
	if count != 0 {
		t.Fatalf("count = %d, want 0", count)
	}
}

func TestEnqueueSkipsActiveDuplicateForSameApp(t *testing.T) {
	store := newTestStore(t)

	first, created, err := store.Enqueue("same prompt", "codex")
	if err != nil {
		t.Fatalf("Enqueue(first) error = %v", err)
	}
	if !created {
		t.Fatal("Enqueue(first) created = false, want true")
	}

	dup, created, err := store.Enqueue("  same prompt  ", "codex")
	if err != nil {
		t.Fatalf("Enqueue(duplicate) error = %v", err)
	}
	if created {
		t.Fatal("Enqueue(duplicate) created = true, want false")
	}
	if dup.QID != first.QID {
		t.Fatalf("duplicate QID = %s, want %s", dup.QID, first.QID)
	}

	count, err := store.Count()
	if err != nil {
		t.Fatalf("Count() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}
}

func TestEnqueueAllowsSamePromptForDifferentApp(t *testing.T) {
	store := newTestStore(t)

	if _, _, err := store.Enqueue("same prompt", "codex"); err != nil {
		t.Fatalf("Enqueue(codex) error = %v", err)
	}
	other, created, err := store.Enqueue("same prompt", "claude")
	if err != nil {
		t.Fatalf("Enqueue(claude) error = %v", err)
	}
	if !created {
		t.Fatal("Enqueue(claude) created = false, want true")
	}
	if other.App != "claude" {
		t.Fatalf("other app = %s, want claude", other.App)
	}

	count, err := store.Count()
	if err != nil {
		t.Fatalf("Count() error = %v", err)
	}
	if count != 2 {
		t.Fatalf("count = %d, want 2", count)
	}
}

func TestEnqueueAllowsPromptAfterTerminalStatus(t *testing.T) {
	store := newTestStore(t)

	first, _, err := store.Enqueue("repeat later", "codex")
	if err != nil {
		t.Fatalf("Enqueue(first) error = %v", err)
	}
	if _, err := store.Next("codex"); err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	if _, err := store.Complete(first.QID, "done"); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}

	second, created, err := store.Enqueue("repeat later", "codex")
	if err != nil {
		t.Fatalf("Enqueue(second) error = %v", err)
	}
	if !created {
		t.Fatal("Enqueue(second) created = false, want true")
	}
	if second.QID == first.QID {
		t.Fatalf("second QID = first QID %s, want new session", second.QID)
	}
}

func TestParseRateLimitDurationRelativeText(t *testing.T) {
	tests := []struct {
		name string
		text string
		want time.Duration
	}{
		{name: "minutes", text: "Please try again in 5 minutes.", want: 5 * time.Minute},
		{name: "compact", text: "Rate limit resets in 2h 30m.", want: 150 * time.Minute},
		{name: "hour abbreviation", text: "Retry after 1 hr.", want: time.Hour},
		{name: "seconds", text: "Too many requests, retry after 90 seconds.", want: 90 * time.Second},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseRateLimitDuration(tt.text)
			if got != tt.want {
				t.Fatalf("ParseRateLimitDuration(%q) = %s, want %s", tt.text, got, tt.want)
			}
		})
	}
}

func TestParseRateLimitDurationAbsoluteHourText(t *testing.T) {
	now := time.Now()
	target := now.Add(2 * time.Hour).Truncate(time.Hour)
	hour := target.Format("3pm")

	got := ParseRateLimitDuration("Message limit reached. Try again at " + hour + ".")
	if got <= 0 || got > 3*time.Hour {
		t.Fatalf("ParseRateLimitDuration(hour text) = %s, want positive duration near next hour", got)
	}
}

func TestRateLimitStoresResetTimeAndSkipsNext(t *testing.T) {
	store := newTestStore(t)

	created, err := store.Create("limited", "codex")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if _, err := store.Next("codex"); err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	if err := store.RateLimit(created.QID, "Rate limit reached. Try again in 2 minutes."); err != nil {
		t.Fatalf("RateLimit() error = %v", err)
	}

	limited, err := store.Get(created.QID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if limited.Status != StatusRateLimited {
		t.Fatalf("status = %s, want rate_limited", limited.Status)
	}
	if limited.NextRetryAt == nil {
		t.Fatal("NextRetryAt = nil, want timestamp")
	}
	remaining := time.Until(*limited.NextRetryAt)
	if remaining < time.Minute || remaining > 3*time.Minute {
		t.Fatalf("remaining = %s, want around 2m", remaining)
	}

	next, err := store.Next("codex")
	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	if next != nil {
		t.Fatalf("Next() = %v, want nil while rate limited", next)
	}
}

func TestRateLimitSkipsOtherPendingSessionsForSameApp(t *testing.T) {
	store := newTestStore(t)

	first, err := store.Create("first", "codex")
	if err != nil {
		t.Fatalf("Create(first) error = %v", err)
	}
	if _, err := store.Create("second", "codex"); err != nil {
		t.Fatalf("Create(second) error = %v", err)
	}
	if _, err := store.Create("other app", "claude"); err != nil {
		t.Fatalf("Create(other app) error = %v", err)
	}
	if _, err := store.Next("codex"); err != nil {
		t.Fatalf("Next(codex) error = %v", err)
	}
	if err := store.RateLimit(first.QID, "Rate limit reached. Try again in 2 minutes."); err != nil {
		t.Fatalf("RateLimit() error = %v", err)
	}

	codexNext, err := store.Next("codex")
	if err != nil {
		t.Fatalf("Next(codex) after app rate limit error = %v", err)
	}
	if codexNext != nil {
		t.Fatalf("Next(codex) = %v, want nil while app is rate limited", codexNext)
	}

	claudeNext, err := store.Next("claude")
	if err != nil {
		t.Fatalf("Next(claude) error = %v", err)
	}
	if claudeNext == nil {
		t.Fatal("Next(claude) = nil, want unaffected app session")
	}
}

func TestRateLimitAppSkipsPendingSessionsForApp(t *testing.T) {
	store := newTestStore(t)

	if _, err := store.Create("codex work", "codex"); err != nil {
		t.Fatalf("Create(codex) error = %v", err)
	}
	if _, err := store.Create("claude work", "claude"); err != nil {
		t.Fatalf("Create(claude) error = %v", err)
	}

	if err := store.RateLimitApp("codex", time.Now().Add(2*time.Minute)); err != nil {
		t.Fatalf("RateLimitApp() error = %v", err)
	}

	codexNext, err := store.Next("codex")
	if err != nil {
		t.Fatalf("Next(codex) error = %v", err)
	}
	if codexNext != nil {
		t.Fatalf("Next(codex) = %v, want nil while app is rate limited", codexNext)
	}

	claudeNext, err := store.Next("claude")
	if err != nil {
		t.Fatalf("Next(claude) error = %v", err)
	}
	if claudeNext == nil {
		t.Fatal("Next(claude) = nil, want unaffected app session")
	}
}

func TestNextDeletesStalePendingIndex(t *testing.T) {
	store := newTestStore(t)

	first, err := store.Create("already done", "codex")
	if err != nil {
		t.Fatalf("Create(first) error = %v", err)
	}
	if _, err := store.Next("codex"); err != nil {
		t.Fatalf("Next(first) error = %v", err)
	}
	if _, err := store.Complete(first.QID, "done"); err != nil {
		t.Fatalf("Complete(first) error = %v", err)
	}
	if err := store.db.Update(func(tx *bbolt.Tx) error {
		return indexStatusAt(tx, first.QID, StatusPending, first.CreatedAt.Add(-time.Second))
	}); err != nil {
		t.Fatalf("insert stale pending index: %v", err)
	}

	second, err := store.Create("real work", "codex")
	if err != nil {
		t.Fatalf("Create(second) error = %v", err)
	}

	claimed, err := store.Next("codex")
	if err != nil {
		t.Fatalf("Next(codex) error = %v", err)
	}
	if claimed == nil || claimed.QID != second.QID {
		t.Fatalf("Next(codex) = %v, want %s", claimed, second.QID)
	}

	var staleCount int
	if err := store.db.View(func(tx *bbolt.Tx) error {
		c := tx.Bucket([]byte("by_status")).Cursor()
		prefix := []byte(string(StatusPending) + "/")
		for k, _ := c.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, _ = c.Next() {
			if bytes.HasSuffix(k, []byte("-"+first.QID)) {
				staleCount++
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("count stale pending index: %v", err)
	}
	if staleCount != 0 {
		t.Fatalf("stale pending index count = %d, want 0", staleCount)
	}
}
