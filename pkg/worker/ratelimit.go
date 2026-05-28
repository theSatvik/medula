package worker

import (
	"errors"
	"strings"

	"github.com/theSatvik/medula/pkg/session"
)

type rateLimitError struct {
	message string
}

func (e *rateLimitError) Error() string {
	return "rate limited: " + e.message
}

func asRateLimitError(err error) (*rateLimitError, bool) {
	var target *rateLimitError
	if errors.As(err, &target) {
		return target, true
	}
	return nil, false
}

func responseTextAfterPrompt(visibleText, prompt, fullPrompt string) (string, bool) {
	text := strings.TrimSpace(visibleText)
	for _, marker := range []string{fullPrompt, prompt} {
		marker = strings.TrimSpace(marker)
		if marker == "" {
			continue
		}
		if idx := strings.LastIndex(text, marker); idx >= 0 {
			return strings.TrimSpace(text[idx+len(marker):]), true
		}
	}
	return text, false
}

func detectRateLimit(text string) (string, bool) {
	lower := strings.ToLower(text)
	hasTiming := session.ParseRateLimitDuration(text) > 0
	if hasTiming && containsAny(lower, []string{"try again", "limit", "reset", "available", "come back", "retry"}) {
		return rateLimitExcerpt(text), true
	}
	if containsAny(lower, []string{
		"rate limit",
		"rate limited",
		"too many requests",
		"429",
		"usage limit",
		"message limit",
		"limit reached",
		"quota exceeded",
		"try again later",
	}) {
		return rateLimitExcerpt(text), true
	}
	return "", false
}

func containsAny(text string, needles []string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

func rateLimitExcerpt(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	matches := make([]string, 0, 3)
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		lower := strings.ToLower(trimmed)
		if containsAny(lower, []string{"rate", "limit", "retry", "try again", "reset", "quota", "request"}) {
			matches = append(matches, trimmed)
		}
		if len(matches) == 3 {
			break
		}
	}
	if len(matches) > 0 {
		return trimLength(strings.Join(matches, " | "), 1000)
	}
	return trimLength(strings.TrimSpace(text), 1000)
}

func trimLength(text string, max int) string {
	if len(text) <= max {
		return text
	}
	return text[:max] + "..."
}
