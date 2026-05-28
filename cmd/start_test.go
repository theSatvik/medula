package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWaitForDaemonReadyWithPaths(t *testing.T) {
	dir := t.TempDir()
	pidPath := filepath.Join(dir, "medula.pid")
	keeperPath := filepath.Join(dir, "caffeinate.pid")
	if err := os.WriteFile(pidPath, []byte("123"), 0644); err != nil {
		t.Fatalf("write pid: %v", err)
	}
	if err := os.WriteFile(keeperPath, []byte("456"), 0644); err != nil {
		t.Fatalf("write keeper pid: %v", err)
	}

	err := waitForDaemonReadyWithPaths(pidPath, keeperPath, 50*time.Millisecond, time.Millisecond, func(pid int) bool {
		return pid == 123 || pid == 456
	})
	if err != nil {
		t.Fatalf("waitForDaemonReadyWithPaths() error = %v", err)
	}
}

func TestWaitForDaemonReadyRequiresKeeper(t *testing.T) {
	dir := t.TempDir()
	pidPath := filepath.Join(dir, "medula.pid")
	keeperPath := filepath.Join(dir, "caffeinate.pid")
	if err := os.WriteFile(pidPath, []byte("123"), 0644); err != nil {
		t.Fatalf("write pid: %v", err)
	}

	err := waitForDaemonReadyWithPaths(pidPath, keeperPath, 5*time.Millisecond, time.Millisecond, func(pid int) bool {
		return pid == 123
	})
	if err == nil {
		t.Fatal("waitForDaemonReadyWithPaths() error = nil, want keeper readiness error")
	}
	if !strings.Contains(err.Error(), "keeper pid file not ready") {
		t.Fatalf("error = %q, want keeper readiness context", err)
	}
}
