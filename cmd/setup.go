package cmd

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/theSatvik/medula/pkg/proxy"
	"github.com/theSatvik/medula/pkg/session"
)

var setupCmd = &cobra.Command{
	Use:     "setup",
	Short:   "One-time setup: install capture helper, bind hotkey, configure",
	GroupID: "main",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runSetup(true)
	},
}

type setupState struct {
	CaptureServiceInstalled bool
	HotkeyRegistered        bool
	AccessibilityGranted    bool
}

func (s setupState) Ready() bool {
	return s.CaptureServiceInstalled && s.HotkeyRegistered && s.AccessibilityGranted
}

func (s setupState) MissingSummary() string {
	var missing []string
	if !s.CaptureServiceInstalled {
		missing = append(missing, "capture service")
	}
	if !s.HotkeyRegistered {
		missing = append(missing, "hotkey")
	}
	if !s.AccessibilityGranted {
		missing = append(missing, "Accessibility permission")
	}
	if len(missing) == 0 {
		return "nothing"
	}
	return strings.Join(missing, ", ")
}

func currentSetupState() setupState {
	return setupState{
		CaptureServiceInstalled: pathExists(servicePath()),
		HotkeyRegistered:        hotkeyRegistered(),
		AccessibilityGranted:    accessibilityGranted(),
	}
}

func ensureSetupBeforeStart() error {
	state := currentSetupState()
	if state.Ready() {
		return nil
	}
	missing := state.MissingSummary()
	if !stdinIsTerminal() {
		fmt.Printf("  Setup incomplete (%s). Run `medula setup` to enable hotkey capture.\n", missing)
		return nil
	}
	if !ask(fmt.Sprintf("\n  Setup incomplete (%s). Run medula setup now?", missing)) {
		fmt.Println("  Continuing without hotkey setup. Run `medula setup` later.")
		return nil
	}
	return runSetup(false)
}

func runSetup(confirm bool) error {
	if confirm {
		confirmed := ask("\n  Medula Setup will:\n" +
			"    1. Install 'Medula Capture' macOS Service\n" +
			"    2. Bind Cmd+Option+M as the capture hotkey\n" +
			"    3. Request Accessibility permission if needed\n\n  Proceed?")
		if !confirmed {
			fmt.Println("  Cancelled.")
			return nil
		}
	}

	fmt.Println("\n── Step 1: Capture Service ──")
	if err := installCaptureService(); err != nil {
		return fmt.Errorf("install capture service: %w", err)
	}
	fmt.Println("  ✓ Medula Capture service installed")

	fmt.Println("\n── Step 2: Hotkey (Cmd+Option+M) ──")
	bindHotkey()
	exec.Command("osascript", "-e", `display notification "Hotkey set up for Medula Capture" with title "Medula"`).Run()
	installSkhd()

	fmt.Println("\n── Step 3: Permissions ──")
	checkPermissions()

	fmt.Println("\n── Step 4: Proxy (optional) ──")
	if err := proxy.EnsureCA(); err != nil {
		fmt.Printf("  ⚠ proxy CA: %v\n", err)
	} else if ask("  Set up MITM proxy for rate-limit detection?") {
		fmt.Printf("  CA cert: %s\n", proxy.CACertPath())
		fmt.Println("  To trust it (for HTTPS inspection):")
		fmt.Println("    sudo security add-trusted-cert -d -r trustRoot -k \\")
		fmt.Println("      /Library/Keychains/System.keychain " + proxy.CACertPath())
		fmt.Println("  Then run:")
		fmt.Println("    medula start --proxy 8443")
		fmt.Println("    HTTPS_PROXY=http://127.0.0.1:8443 open -a Codex")
	}

	fmt.Println("\n── Step 5: Verify ──")
	runDiagnostics()

	fmt.Println("\n✓ Setup done. Select any text on your screen and press Cmd+Option+M.")
	fmt.Println("  Then run: medula queue")
	return nil
}

func installCaptureService() error {
	serviceDir := filepath.Join(homeDir(), "Library", "Services", "Medula Capture.workflow", "Contents")
	if err := os.MkdirAll(serviceDir, 0755); err != nil {
		return fmt.Errorf("create service directory: %w", err)
	}
	medulaBin, err := medulaExecutablePath()
	if err != nil {
		return err
	}

	infoPlist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>NSServices</key>
	<array>
		<dict>
			<key>NSMenuItem</key>
			<dict>
				<key>default</key>
				<string>Queue in Medula</string>
			</dict>
			<key>NSMessage</key>
			<string>runWorkflowAsService</string>
			<key>NSSendTypes</key>
			<array>
				<string>public.plain-text</string>
			</array>
		</dict>
	</array>
</dict>
</plist>`
	if err := os.WriteFile(filepath.Join(serviceDir, "Info.plist"), []byte(infoPlist), 0644); err != nil {
		return fmt.Errorf("write Info.plist: %w", err)
	}

	wflow := captureWorkflowDocument(medulaBin)
	if err := os.WriteFile(filepath.Join(serviceDir, "document.wflow"), []byte(wflow), 0644); err != nil {
		return fmt.Errorf("write document.wflow: %w", err)
	}

	exec.Command("/usr/bin/killall", "pbs", "cfprefsd").Run()
	return nil
}

func captureWorkflowDocument(medulaBin string) string {
	command := fmt.Sprintf(`export PATH="$PATH:/opt/homebrew/bin:/usr/local/bin:$HOME/go/bin"
%s capture --clear`, shellQuote(medulaBin))
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>AMDocumentVersion</key>
	<string>2</string>
	<key>actions</key>
	<array>
		<dict>
			<key>action</key>
			<dict>
				<key>AMActionVersion</key>
				<string>1.1.1</string>
				<key>AMApplication</key>
				<string></string>
				<key>ActionBundlePath</key>
				<string>/System/Library/Automator/Run Shell Script.action</string>
				<key>ActionName</key>
				<string>Run Shell Script</string>
				<key>ActionProperties</key>
				<dict>
					<key>COMMAND_STRING</key>
					<string>%s</string>
					<key>inputMethod</key>
					<integer>0</integer>
					<key>outputMethod</key>
					<integer>0</integer>
					<key>timeout</key>
					<integer>30</integer>
				</dict>
				<key>ActionUUID</key>
				<string>medula-capture-action</string>
				<key>BundleIdentifier</key>
				<string>com.apple.automator.RunShellScript</string>
				<key>CFBundleIdentifier</key>
				<string>com.apple.automator.RunShellScript</string>
				<key>CanShowItems</key>
				<true/>
				<key>Category</key>
				<dict>
					<key>AMCategoryName</key>
					<string>Text</string>
				</dict>
				<key>DisableOutput</key>
				<dict/>
				<key>IsRequired</key>
				<true/>
				<key>Location</key>
				<string>/System/Library/Automator/Run Shell Script.action</string>
				<key>Name</key>
				<string>Run Shell Script</string>
				<key>NibName</key>
				<string>RunShellScriptCell</string>
				<key>Output</key>
				<dict/>
				<key>UsesInput</key>
				<true/>
			</dict>
			<key>actionDescription</key>
			<string>Queues selected text in Medula</string>
			<key>actionName</key>
			<string>Run Shell Script</string>
			<key>actionUUID</key>
			<string>medula-capture-action</string>
			<key>isViewVisible</key>
			<false/>
		</dict>
	</array>
	<key>inputType</key>
	<string>text</string>
</dict>
</plist>`, xmlText(command))
}

func medulaExecutablePath() (string, error) {
	if wrapper := os.Getenv("MEDULA_WRAPPER"); wrapper != "" {
		absWrapper, err := filepath.Abs(wrapper)
		if err != nil {
			return "", fmt.Errorf("resolve wrapper path: %w", err)
		}
		return absWrapper, nil
	}
	bin, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("find executable: %w", err)
	}
	absBin, err := filepath.Abs(bin)
	if err != nil {
		return "", fmt.Errorf("resolve executable path: %w", err)
	}
	return absBin, nil
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func xmlText(value string) string {
	var buf bytes.Buffer
	xml.EscapeText(&buf, []byte(value))
	return buf.String()
}

func bindHotkey() {
	defaultsCmd := exec.Command("defaults", "write", "com.apple.services",
		"NSUserKeyEquivalents", "-dict-add",
		"Medula Capture", "@~m")
	if out, err := defaultsCmd.CombinedOutput(); err != nil {
		fmt.Printf("  ⚠ Auto-bind failed: %s\n", strings.TrimSpace(string(out)))
		fmt.Println("  → Open System Settings → Keyboard → Keyboard Shortcuts → Services")
		fmt.Println("    Find 'Queue in Medula' under Text, click (none), press ⌘⌥M")
		exec.Command("open", "x-apple.systempreferences:com.apple.preference.keyboard?Services").Run()
		ask("  Press Enter after binding the hotkey")
	} else {
		exec.Command("/usr/bin/killall", "pbs", "cfprefsd").Run()
		fmt.Println("  ✓ Cmd+Option+M bound")
	}
}

func installSkhd() {
	home := homeDir()
	skhdrc := filepath.Join(home, ".skhdrc")
	if _, err := os.Stat(skhdrc); err == nil {
		return
	}
	if !ask("  Install skhd for reliable global hotkey? (brew install)") {
		return
	}
	if out, err := exec.Command("brew", "install", "koekeishiya/formulae/skhd").CombinedOutput(); err != nil {
		fmt.Printf("  ⚠ skhd install failed: %s\n", strings.TrimSpace(string(out)))
		return
	}
	medulaBin, err := medulaExecutablePath()
	if err != nil {
		fmt.Printf("  ⚠ medula binary lookup failed: %v\n", err)
		return
	}
	config := fmt.Sprintf(`cmd + alt - m : %s capture --clear
`, shellQuote(medulaBin))
	if err := os.WriteFile(skhdrc, []byte(config), 0644); err != nil {
		fmt.Printf("  ⚠ skhd config failed: %v\n", err)
		return
	}
	if out, err := exec.Command("brew", "services", "start", "skhd").CombinedOutput(); err != nil {
		fmt.Printf("  ⚠ skhd service start failed: %s\n", strings.TrimSpace(string(out)))
		return
	}
	fmt.Println("  ✓ skhd installed, Cmd+Option+M bound via skhd")
}

func checkPermissions() {
	out, err := exec.Command("osascript", "-e", `
tell application "System Events"
	set procs to name of every process whose frontmost is true
end tell
`).Output()
	if err != nil {
		fmt.Println("  ⚠ Need Accessibility permission")
		fmt.Println("  → System Settings → Privacy & Security → Accessibility")
		exec.Command("open", "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility").Run()
		ask("  Press Enter after granting access")
	} else {
		fmt.Printf("  ✓ Accessibility OK (frontmost: %s)\n", strings.TrimSpace(string(out)))
	}
}

func runDiagnostics() {
	bin, err := exec.LookPath("medula")
	if err == nil {
		fmt.Printf("  ✓ Binary: %s\n", bin)
	}
	binVer, _ := exec.Command("medula", "version").Output()
	fmt.Printf("    %s", binVer)

	if store, err := session.NewStore(session.DefaultDBPath()); err == nil {
		n, _ := store.Count()
		store.Close()
		fmt.Printf("  ✓ DB: %s (%d sessions)\n", session.DefaultDBPath(), n)
	}

	if _, err := os.Stat(servicePath()); err == nil {
		fmt.Printf("  ✓ Service: %s\n", servicePath())
	}

	if hotkeyRegistered() {
		fmt.Println("  ✓ Hotkey: registered in system preferences")
	}
}

func servicePath() string {
	return filepath.Join(homeDir(), "Library", "Services", "Medula Capture.workflow")
}

func homeDir() string {
	d, _ := os.UserHomeDir()
	return d
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func hotkeyRegistered() bool {
	out, _ := exec.Command("defaults", "read", "com.apple.services", "NSUserKeyEquivalents").Output()
	return strings.Contains(string(out), "Medula Capture")
}

func accessibilityGranted() bool {
	out, err := exec.Command("osascript", "-e",
		`tell application "System Events" to get name of first process whose frontmost is true`).Output()
	return err == nil && len(strings.TrimSpace(string(out))) > 0
}

func stdinIsTerminal() bool {
	info, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

func ask(prompt string) bool {
	fmt.Print(prompt + " [Y/n] ")
	var r string
	fmt.Scanln(&r)
	r = strings.TrimSpace(strings.ToLower(r))
	return r == "" || r == "y" || r == "yes"
}

func init() {
	rootCmd.AddCommand(setupCmd)
}
