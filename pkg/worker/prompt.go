package worker

import (
	"fmt"
	"strings"
)

const (
	DefaultPromptPrefix = "Work autonomously. If the task is clear, choose reasonable defaults and proceed. Ask for input only when blocked by missing information."
	promptStartMarker   = "[medula-task]"
	promptEndMarker     = "[/medula-task]"
)

func BuildPrompt(prompt, prefix string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" || strings.Contains(prompt, promptStartMarker) {
		return prompt
	}
	return fmt.Sprintf("%s\n\n%s\n%s\n%s", prefix, promptStartMarker, strings.TrimSpace(prompt), promptEndMarker)
}
