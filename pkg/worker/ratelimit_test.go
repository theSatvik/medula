package worker

import (
	"strings"
	"testing"
)

func TestDetectRateLimitWithResetTime(t *testing.T) {
	msg, ok := detectRateLimit("You've hit the message limit. Please try again in 12 minutes.")
	if !ok {
		t.Fatal("detectRateLimit() ok = false, want true")
	}
	if !strings.Contains(strings.ToLower(msg), "message limit") {
		t.Fatalf("rate-limit message = %q, want relevant excerpt", msg)
	}
}

func TestDetectRateLimitWithStatusCode(t *testing.T) {
	if _, ok := detectRateLimit("429: too many requests"); !ok {
		t.Fatal("detectRateLimit() ok = false, want true")
	}
}

func TestDetectRateLimitWithShortRetryText(t *testing.T) {
	if _, ok := detectRateLimit("Retry after 30 seconds"); !ok {
		t.Fatal("detectRateLimit() ok = false, want true")
	}
}

func TestResponseTextAfterPromptUsesLatestPromptSuffix(t *testing.T) {
	visible := "old message limit reached\nprompt one\nold answer\nprompt one\nTry again in 12 minutes"
	got, ok := responseTextAfterPrompt(visible, "prompt one", "")
	if !ok {
		t.Fatal("responseTextAfterPrompt() ok = false, want true")
	}
	if got != "Try again in 12 minutes" {
		t.Fatalf("responseTextAfterPrompt() = %q", got)
	}
}

func TestResponseTextAfterPromptSupportsWrappedPrompt(t *testing.T) {
	fullPrompt := "Work autonomously.\n\nactual prompt"
	visible := "conversation\n" + fullPrompt + "\nMessage limit reached. Try again at 3pm."
	got, ok := responseTextAfterPrompt(visible, "actual prompt", fullPrompt)
	if !ok {
		t.Fatal("responseTextAfterPrompt() ok = false, want true")
	}
	if !strings.Contains(got, "Message limit reached") {
		t.Fatalf("responseTextAfterPrompt() = %q", got)
	}
}

func TestDetectRateLimitIgnoresNormalLimitText(t *testing.T) {
	if _, ok := detectRateLimit("Limit your answer to two paragraphs and continue."); ok {
		t.Fatal("detectRateLimit() ok = true, want false")
	}
}
