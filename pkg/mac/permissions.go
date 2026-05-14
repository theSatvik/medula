package mac

import (
	"os/exec"
	"strings"
)

func HasAccessibility() bool {
	out, err := exec.Command("osascript", "-e",
		`tell application "System Events" to get name of first process whose frontmost is true`,
	).Output()
	return err == nil && len(out) > 0
}

func HasAutomation(targetBundle string) bool {
	script := `
tell application "System Events"
	set hasPermission to exists (processes where bundle identifier is "` + targetBundle + `")
end tell
return hasPermission
`
	out, err := exec.Command("osascript", "-e", script).Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == "true"
}

func OpenAccessibilitySettings() {
	exec.Command("open",
		"x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility",
	).Run()
}

func OpenAutomationSettings() {
	exec.Command("open",
		"x-apple.systempreferences:com.apple.preference.security?Privacy_Automation",
	).Run()
}
