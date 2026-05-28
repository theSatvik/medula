package service

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const Label = "com.satvikshrivas.medula"

type Config struct {
	BinaryPath   string
	Workers      []string
	Cooldown     time.Duration
	ResponseWait time.Duration
	PromptPrefix string
	ProxyPort    int
}

type Status struct {
	Label     string
	PlistPath string
	Installed bool
	Loaded    bool
	PID       int
}

func LaunchAgentPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", Label+".plist")
}

func LogPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "medula", "medula.launchd.log")
}

func ErrorLogPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "medula", "medula.launchd.err.log")
}

func Install(cfg Config) error {
	if cfg.BinaryPath == "" {
		bin, err := os.Executable()
		if err != nil {
			return fmt.Errorf("find binary: %w", err)
		}
		cfg.BinaryPath = bin
	}
	absBin, err := filepath.Abs(cfg.BinaryPath)
	if err != nil {
		return fmt.Errorf("resolve binary path: %w", err)
	}
	cfg.BinaryPath = absBin

	if err := os.MkdirAll(filepath.Dir(LaunchAgentPath()), 0755); err != nil {
		return fmt.Errorf("create launch agents dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(LogPath()), 0755); err != nil {
		return fmt.Errorf("create log dir: %w", err)
	}
	if err := os.WriteFile(LaunchAgentPath(), []byte(plist(cfg)), 0644); err != nil {
		return fmt.Errorf("write launch agent: %w", err)
	}
	return nil
}

func Uninstall() error {
	if err := Stop(); err != nil && !isLaunchctlMissing(err) {
		return err
	}
	if err := os.Remove(LaunchAgentPath()); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove launch agent: %w", err)
	}
	return nil
}

func Start() error {
	if _, err := os.Stat(LaunchAgentPath()); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("service is not installed")
		}
		return fmt.Errorf("stat launch agent: %w", err)
	}
	if err := launchctl("bootstrap", domain(), LaunchAgentPath()); err != nil && !strings.Contains(err.Error(), "already bootstrapped") {
		if fallbackErr := launchctl("load", LaunchAgentPath()); fallbackErr != nil {
			return err
		}
	}
	if err := launchctl("kickstart", "-k", target()); err != nil && !strings.Contains(err.Error(), "No such process") {
		return err
	}
	return nil
}

func Stop() error {
	if err := launchctl("bootout", target()); err != nil {
		if fallbackErr := launchctl("unload", LaunchAgentPath()); fallbackErr != nil {
			if strings.Contains(err.Error(), "No such process") || strings.Contains(err.Error(), "Could not find service") {
				return nil
			}
			return err
		}
	}
	return nil
}

func Inspect() (*Status, error) {
	st := &Status{
		Label:     Label,
		PlistPath: LaunchAgentPath(),
	}
	if _, err := os.Stat(LaunchAgentPath()); err == nil {
		st.Installed = true
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("stat launch agent: %w", err)
	}

	out, err := exec.Command("launchctl", "print", target()).CombinedOutput()
	if err == nil {
		st.Loaded = true
		st.PID = parseLaunchctlPID(string(out))
	}
	return st, nil
}

func ProgramArguments(cfg Config) []string {
	args := []string{cfg.BinaryPath, "daemon"}
	for _, worker := range cfg.Workers {
		args = append(args, "--worker", worker)
	}
	if cfg.Cooldown > 0 {
		args = append(args, "--cooldown", cfg.Cooldown.String())
	}
	if cfg.ResponseWait > 0 {
		args = append(args, "--response-time", cfg.ResponseWait.String())
	}
	args = append(args, "--prompt-prefix", cfg.PromptPrefix)
	if cfg.ProxyPort > 0 {
		args = append(args, "--proxy", strconv.Itoa(cfg.ProxyPort))
	}
	return args
}

func plist(cfg Config) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString(`<plist version="1.0">` + "\n")
	b.WriteString("<dict>\n")
	writeKeyString(&b, "Label", Label)
	b.WriteString("\t<key>ProgramArguments</key>\n")
	b.WriteString("\t<array>\n")
	for _, arg := range ProgramArguments(cfg) {
		b.WriteString("\t\t<string>")
		b.WriteString(escape(arg))
		b.WriteString("</string>\n")
	}
	b.WriteString("\t</array>\n")
	writeKeyBool(&b, "RunAtLoad", true)
	writeKeyString(&b, "StandardOutPath", LogPath())
	writeKeyString(&b, "StandardErrorPath", ErrorLogPath())
	b.WriteString("</dict>\n")
	b.WriteString("</plist>\n")
	return b.String()
}

func writeKeyString(b *strings.Builder, key, value string) {
	b.WriteString("\t<key>")
	b.WriteString(escape(key))
	b.WriteString("</key>\n")
	b.WriteString("\t<string>")
	b.WriteString(escape(value))
	b.WriteString("</string>\n")
}

func writeKeyBool(b *strings.Builder, key string, value bool) {
	b.WriteString("\t<key>")
	b.WriteString(escape(key))
	b.WriteString("</key>\n")
	if value {
		b.WriteString("\t<true/>\n")
		return
	}
	b.WriteString("\t<false/>\n")
}

func escape(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func launchctl(args ...string) error {
	out, err := exec.Command("launchctl", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("launchctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func domain() string {
	return fmt.Sprintf("gui/%d", os.Getuid())
}

func target() string {
	return domain() + "/" + Label
}

func parseLaunchctlPID(output string) int {
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "pid = ") {
			continue
		}
		pid, _ := strconv.Atoi(strings.TrimPrefix(line, "pid = "))
		return pid
	}
	return 0
}

func isLaunchctlMissing(err error) bool {
	return strings.Contains(err.Error(), "executable file not found")
}
