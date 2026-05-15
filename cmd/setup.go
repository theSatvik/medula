package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/proxy"
	"github.com/satvikshrivas/medula/pkg/session"
)

var setupCmd = &cobra.Command{
	Use:     "setup",
	Short:   "One-time setup: install service, bind hotkey, configure",
	GroupID: "lifecycle",
	RunE: func(cmd *cobra.Command, args []string) error {
	confirmed := ask("\n  Medula Setup will:\n" +
		"    1. Install 'Medula Capture' macOS Service\n" +
		"    2. Bind Cmd+Option+M as the capture hotkey\n" +
		"    3. Request Accessibility permission if needed\n\n  Proceed?")
		if !confirmed {
			fmt.Println("  Cancelled.")
			return nil
		}

		fmt.Println("\n── Step 1: Service ──")
		installService()
		fmt.Println("  ✓ Medula Capture service installed")

	fmt.Println("\n── Step 2: Hotkey (Cmd+Option+M) ──")
	bindHotkey()
	exec.Command("osascript", "-e", `display notification "Hotkey set up for Medula Capture" with title "Medula"`).Run()
	installSkhd()

	fmt.Println("\n── Step 3: Permissions ──")
		checkPermissions()

	fmt.Println("\n── Step 4: Proxy (optional) ──")
	if ask("  Set up MITM proxy for rate-limit detection? (requires trusting a CA cert)") {
		caPath := proxy.CACertPath()
		if _, err := os.Stat(caPath); err != nil {
			proxy.NewProxy(nil, 0)
			proxy.NewStore()
		}
		fmt.Printf("  CA cert: %s\n", proxy.CACertPath())
		fmt.Println("  To trust it:")
		fmt.Println("    sudo security add-trusted-cert -d -r trustRoot -k /Library/Keychains/System.keychain " + proxy.CACertPath())
		fmt.Println("  Then run: medula start --proxy 8443")
		fmt.Println("  And set HTTPS_PROXY=http://127.0.0.1:8443 for your AI apps")
	}

	fmt.Println("\n── Step 5: Verify ──")
	runDiagnostics()

	fmt.Println("\n✓ Setup done. Select any text on your screen and press Cmd+Option+M.")
	fmt.Println("  Then run: medula queue list")
		return nil
	},
}

func installService() {
	serviceDir := filepath.Join(homeDir(), "Library", "Services", "Medula Capture.workflow", "Contents")
	os.MkdirAll(serviceDir, 0755)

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
	os.WriteFile(filepath.Join(serviceDir, "Info.plist"), []byte(infoPlist), 0644)

	wflow := `<?xml version="1.0" encoding="UTF-8"?>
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
					<string>export PATH="$PATH:/opt/homebrew/bin:/usr/local/bin:$HOME/go/bin"
medula capture</string>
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
</plist>`
	os.WriteFile(filepath.Join(serviceDir, "document.wflow"), []byte(wflow), 0644)

	exec.Command("/usr/bin/killall", "pbs", "cfprefsd").Run()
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
	medulaBin, _ := exec.LookPath("medula")
	if medulaBin == "" {
		medulaBin = home + "/go/bin/medula"
	}
	config := fmt.Sprintf(`cmd + alt - m : %s capture
`, medulaBin)
	os.WriteFile(skhdrc, []byte(config), 0644)
	exec.Command("brew", "services", "start", "skhd").Run()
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

	out, _ := exec.Command("defaults", "read", "com.apple.services", "NSUserKeyEquivalents").Output()
	if strings.Contains(string(out), "Medula Capture") {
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
