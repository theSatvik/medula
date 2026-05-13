package keeper

import (
	"fmt"
	"os/exec"
	"sync"
)

type Keeper struct {
	cmd     *exec.Cmd
	mu      sync.Mutex
	running bool
	stopCh  chan struct{}
}

func New() *Keeper {
	return &Keeper{
		stopCh: make(chan struct{}),
	}
}

func (k *Keeper) Start(reason string) error {
	k.mu.Lock()
	defer k.mu.Unlock()

	if k.running {
		return fmt.Errorf("keeper is already running")
	}

	args := []string{"-dimsu"}
	if reason != "" {
		args = append(args, "-r", reason)
	}

	cmd := exec.Command("/usr/bin/caffeinate", args...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start caffeinate: %w", err)
	}

	k.cmd = cmd
	k.running = true

	go func() {
		cmd.Wait()
		k.mu.Lock()
		k.running = false
		k.mu.Unlock()
	}()

	return nil
}

func (k *Keeper) Stop() error {
	k.mu.Lock()
	defer k.mu.Unlock()

	if !k.running || k.cmd == nil {
		return nil
	}

	if err := k.cmd.Process.Kill(); err != nil {
		return fmt.Errorf("stop caffeinate: %w", err)
	}

	k.running = false
	k.cmd = nil
	return nil
}

func (k *Keeper) IsRunning() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.running
}

func (k *Keeper) AssertRunning() error {
	if !k.IsRunning() {
		return fmt.Errorf("keeper is not running")
	}
	return nil
}
