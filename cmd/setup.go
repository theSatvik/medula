package cmd

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/config"
	"github.com/satvikshrivas/medula/pkg/session"
)

var setupCmd = &cobra.Command{
	Use:     "setup",
	Short:   "One-time setup: install service, bind hotkey, configure",
	GroupID: "lifecycle",
	RunE: func(cmd *cobra.Command, args []string) error {
		confirmed := ask("This will:\n  1. Create config at ~/.config/medula/config.json\n  2. Install 'Medula Capture' as a macOS Service\n  3. Bind the hotkey Option+Shift+M\n  4. Request Accessibility permissions if needed\n\nProceed?")
		if !confirmed {
			fmt.Println("Cancelled.")
			return nil
		}

		fmt.Println("\n── Step 1: Config ──")
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}
		fmt.Printf("  ✓ Config ready at %s (app: %s)\n", config.Path(), cfg.App)

		if ask("  Set default app name? (current: " + cfg.App + ")") {
			fmt.Print("  Enter app name [codex]: ")
			reader := bufio.NewReader(os.Stdin)
			app, _ := reader.ReadString('\n')
			app = strings.TrimSpace(app)
			if app == "" {
				app = "codex"
			}
			cfg.App = app
			cfg.Save()
			fmt.Printf("  ✓ App set to: %s\n", app)
		}

		fmt.Println("\n── Step 2: macOS Service ──")
		servicePath := filepath.Join(homeDir(), "Library", "Services", "Medula Capture.workflow")
		if _, err := os.Stat(servicePath); err == nil {
			fmt.Println("  ✓ Service already installed")
		} else {
			if err := installService(); err != nil {
				return fmt.Errorf("install service: %w", err)
			}
			fmt.Println("  ✓ Service installed")
		}

		fmt.Println("\n── Step 3: Hotkey (Option+Shift+M) ──")
		if err := bindHotkey(); err != nil {
			fmt.Printf("  ⚠ Could not auto-bind hotkey: %v\n", err)
			fmt.Println("  → Opening System Settings so you can do it manually:")
			fmt.Println("    Keyboard → Keyboard Shortcuts → Services → Text")
			fmt.Println("    Find 'Queue in Medula', click (none), press ⌥⇧M")
			openSystemSettingsServices()
			if ask("  Done? (press Enter after binding the hotkey)") {
				fmt.Println("  ✓ Hotkey bound")
			}
		} else {
			fmt.Println("  ✓ Hotkey Option+Shift+M bound")
		}

		fmt.Println("\n── Step 4: Permissions ──")
		if !hasAccessibilityPermissions() {
			fmt.Println("  Medula Capture needs Accessibility access to read selected text.")
			fmt.Println("  → Opening Privacy & Security settings.")
			fmt.Println("    Grant 'Medula Capture' or 'Terminal' Accessibility access.")
			openAccessibilitySettings()
			if ask("  Granted? (press Enter after granting)") {
				fmt.Println("  ✓ Accessibility access granted")
			}
		} else {
			fmt.Println("  ✓ Accessibility access already granted")
		}

		fmt.Println("\n── Step 5: Test ──")
		fmt.Println("  Select any text on your screen and press Option+Shift+M.")
		fmt.Println("  Then run: medula session list")
		fmt.Println("  You should see your captured text in the queue.")

		store, err := session.NewStore(session.DefaultDBPath())
		if err != nil {
			return fmt.Errorf("open session store: %w", err)
		}
		count, _ := store.Count()
		store.Close()
		if count > 0 {
			fmt.Printf("\n  Queue has %d existing session(s). Run 'medula session list' to see them.\n", count)
		}

		fmt.Println("\n✓ Setup complete. You're ready to go.")
		return nil
	},
}

func installService() error {
	serviceDir := filepath.Join(homeDir(), "Library", "Services", "Medula Capture.workflow", "Contents")
	if err := os.MkdirAll(serviceDir, 0755); err != nil {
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
		return err
	}

	wflow := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>AMApplicationBuild</key>
	<string></string>
	<key>AMApplicationVersion</key>
	<string></string>
	<key>AMDocumentVersion</key>
	<string>2</string>
	<key>actions</key>
	<array>
		<dict>
			<key>action</key>
			<dict>
				<key>AMAccepts</key>
				<dict>
					<key>Container</key>
					<string>List</string>
					<key>Optional</key>
					<true/>
					<key>Types</key>
					<array>
						<string>public.plain-text</string>
					</array>
				</dict>
				<key>AMActionVersion</key>
				<string>1.1.1</string>
				<key>AMApplication</key>
				<string>iTerm2</string>
				<key>AMParameterProperties</key>
				<dict>
					<key>COMMAND_STRING</key>
					<dict/>
					<key>inputMethod</key>
					<dict/>
					<key>outputMethod</key>
					<dict/>
					<key>timeout</key>
					<dict/>
				</dict>
				<key>ActionBundlePath</key>
				<string>/System/Library/Automator/Run Shell Script.action</string>
				<key>ActionName</key>
				<string>Run Shell Script</string>
				<key>ActionProperties</key>
				<dict>
					<key>COMMAND_STRING</key>
					<string>export PATH="$HOME/go/bin:/usr/local/bin:$PATH"
medula capture</string>
					<key>inputMethod</key>
					<integer>0</integer>
					<key>outputMethod</key>
					<integer>0</integer>
					<key>timeout</key>
					<integer>10</integer>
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
	<key>outputType</key>
	<string>text</string>
</dict>
</plist>`

	if err := os.WriteFile(filepath.Join(serviceDir, "document.wflow"), []byte(wflow), 0644); err != nil {
		return err
	}

	exec.Command("/usr/bin/killall", "pbs").Run()
	exec.Command("/usr/bin/killall", "cfprefsd").Run()
	return nil
}

func bindHotkey() error {
	exec.Command("/usr/bin/killall", "pbs").Run()
	exec.Command("/usr/bin/killall", "cfprefsd").Run()

	setAppShortcut := exec.Command("defaults", "write", "com.apple.services",
		"NSUserKeyEquivalents", "-dict-add",
		"Medula Capture", "~$m")
	if out, err := setAppShortcut.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %s", err, strings.TrimSpace(string(out)))
	}

	exec.Command("/usr/bin/killall", "pbs").Run()
	return nil
}

func hasAccessibilityPermissions() bool {
	check := exec.Command("osascript", "-e",
		`tell application "System Events" to get name of first process whose frontmost is true`)
	return check.Run() == nil
}

func openAccessibilitySettings() {
	exec.Command("open", "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility").Run()
}

func openSystemSettingsServices() {
	exec.Command("open", "x-apple.systempreferences:com.apple.preference.keyboard?Services").Run()
}

func ask(prompt string) bool {
	fmt.Print(prompt + " [Y/n] ")
	var response string
	fmt.Scanln(&response)
	response = strings.TrimSpace(strings.ToLower(response))
	return response == "" || response == "y" || response == "yes"
}

func homeDir() string {
	dir, _ := os.UserHomeDir()
	return dir
}

func init() {
	rootCmd.AddCommand(setupCmd)
}
