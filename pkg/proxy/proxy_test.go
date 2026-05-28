package proxy

import (
	"net/http"
	"testing"
	"time"
)

func TestInspectHeadersStoresRetryAfter(t *testing.T) {
	store := NewStore()
	p := &Proxy{rlStore: store}
	resp := &http.Response{
		StatusCode: http.StatusTooManyRequests,
		Header: http.Header{
			"Retry-After": []string{"60"},
		},
	}

	before := time.Now()
	p.inspectHeaders(resp, "api.openai.com")

	info := store.Get("codex")
	if info == nil {
		t.Fatal("rate-limit info = nil, want stored info")
	}
	if info.RetryAfter != 60 {
		t.Fatalf("RetryAfter = %d, want 60", info.RetryAfter)
	}
	remaining := info.ResetAt.Sub(before)
	if remaining < 59*time.Second || remaining > 61*time.Second {
		t.Fatalf("ResetAt delta = %s, want about 60s", remaining)
	}
}

func TestInspectHeadersIgnoresNonLimitedResponses(t *testing.T) {
	store := NewStore()
	p := &Proxy{rlStore: store}
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header: http.Header{
			"X-Ratelimit-Remaining-Requests": []string{"10"},
			"X-Ratelimit-Reset-Requests":     []string{"60"},
		},
	}

	p.inspectHeaders(resp, "api.openai.com")

	if info := store.Get("codex"); info != nil {
		t.Fatalf("rate-limit info = %#v, want nil for non-limited response", info)
	}
}
