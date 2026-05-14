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

func IsAppBusy(bundleID string) bool {
	script := fmt.Sprintf(`
tell application "System Events"
	try
		set appProc to first process whose bundle identifier is "%s"
		if exists (button "Stop" of window 1 of appProc) then
			return "busy"
		end if
		if exists (button "Cancel" of window 1 of appProc) then
			return "busy"
		end if
	end try
end tell
return "idle"
`, bundleID)
	out, err := exec.Command("osascript", "-e", script).Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == "busy"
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
