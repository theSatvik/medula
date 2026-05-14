package cmd

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/session"
)

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Run diagnostics to check if Medula is working",
	GroupID: "lifecycle",
	RunE: func(cmd *cobra.Command, args []string) error {
		ok := true

		bin, err := exec.LookPath("medula")
		if err == nil {
			fmt.Printf("✓  Binary: %s\n", bin)
		} else {
			fmt.Println("✗  Binary not found in PATH")
			ok = false
		}

		verOut, _ := exec.Command("medula", "version").Output()
		fmt.Printf("   Version: %s", verOut)

		if store, err := session.NewStore(session.DefaultDBPath()); err == nil {
			n, _ := store.Count()
			store.Close()
			fmt.Printf("✓  DB: %s (%d sessions)\n", session.DefaultDBPath(), n)
		} else {
			fmt.Printf("✗  DB: %v\n", err)
			ok = false
		}

		home, _ := exec.Command("echo", "$HOME").Output()
		svcPath := strings.TrimSpace(string(home)) + "/Library/Services/Medula Capture.workflow"
		if _, err := exec.Command("test", "-d", svcPath).CombinedOutput(); err == nil {
			fmt.Println("✓  Service: installed")
		} else {
			fmt.Println("✗  Service: not installed (run 'medula setup')")
			ok = false
		}

		svcOut, _ := exec.Command("defaults", "read", "com.apple.services", "NSUserKeyEquivalents").Output()
		if strings.Contains(string(svcOut), "Medula Capture") {
			fmt.Println("✓  Hotkey: Option+Shift+M registered")
		} else {
			fmt.Println("✗  Hotkey: not registered (run 'medula setup')")
			ok = false
		}

		accOut, _ := exec.Command("osascript", "-e",
			`tell application "System Events" to get name of first process whose frontmost is true`).Output()
		if err == nil || len(accOut) > 0 {
			fmt.Printf("✓  Accessibility: granted (frontmost: %s)", strings.TrimSpace(string(accOut)))
		} else {
			fmt.Println("✗  Accessibility: denied (System Settings → Privacy)")
			ok = false
		}

		if ok {
			fmt.Println("\n✓  All checks passed.")
		} else {
			fmt.Println("\n⚠  Some checks failed. Run 'medula setup' to fix.")
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(doctorCmd)
}
