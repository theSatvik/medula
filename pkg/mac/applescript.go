package mac

import (
	"fmt"
	"os/exec"
	"strings"
)

func RunScript(script string) (string, error) {
	out, err := exec.Command("osascript", "-e", script).Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("applescript error: %s", strings.TrimSpace(string(exitErr.Stderr)))
		}
		return "", fmt.Errorf("applescript: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func Keystroke(keys string, modifiers ...string) error {
	var script string
	if len(modifiers) > 0 {
		modList := strings.Join(modifiers, " ")
		script = fmt.Sprintf(
			`tell application "System Events" to keystroke "%s" using {%s}`,
			keys, modList,
		)
	} else {
		script = fmt.Sprintf(
			`tell application "System Events" to keystroke "%s"`,
			keys,
		)
	}
	return exec.Command("osascript", "-e", script).Run()
}

func KeyCode(code int, modifiers ...string) error {
	var modList string
	if len(modifiers) > 0 {
		modList = fmt.Sprintf(` using {%s}`, strings.Join(modifiers, " "))
	}
	script := fmt.Sprintf(
		`tell application "System Events" to key code %d%s`,
		code, modList,
	)
	return exec.Command("osascript", "-e", script).Run()
}
