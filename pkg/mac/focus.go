package mac

import (
	"fmt"
	"os/exec"
	"strings"
)

func FocusApp(bundleID string) error {
	out, err := exec.Command("open", "-b", bundleID).CombinedOutput()
	if err != nil {
		if strings.Contains(string(out), "not find") || strings.Contains(string(out), "not recognized") {
			return fmt.Errorf("app with bundle ID %s not found", bundleID)
		}
		return fmt.Errorf("focus %s: %s", bundleID, strings.TrimSpace(string(out)))
	}
	return nil
}

func FocusAppByName(appName string) error {
	script := fmt.Sprintf(`tell application id "%s" to activate`, appName)
	return exec.Command("osascript", "-e", script).Run()
}

func IsAppRunning(bundleID string) (bool, error) {
	script := fmt.Sprintf(
		`tell application "System Events" to exists (processes where bundle identifier is "%s")`,
		bundleID,
	)
	out, err := exec.Command("osascript", "-e", script).Output()
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(out)) == "true", nil
}
