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
}

func New() *Keeper {
	return &Keeper{}
}

func (k *Keeper) Start() error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.running {
		return nil
	}
	cmd := exec.Command("/usr/bin/caffeinate", "-dimsu")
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

func (k *Keeper) PID() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.running || k.cmd == nil || k.cmd.Process == nil {
		return 0
	}
	return k.cmd.Process.Pid
}
