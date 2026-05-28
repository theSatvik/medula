package worker

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/theSatvik/medula/pkg/app"
)

type Pool struct {
	mu                  sync.Mutex
	workers             map[string]*Worker
	cancels             map[string]context.CancelFunc
	DefaultCooldown     time.Duration
	DefaultResponseWait time.Duration
	DefaultPromptPrefix string
	StartupTimeout      time.Duration
}

func NewPool() *Pool {
	return &Pool{
		workers: make(map[string]*Worker),
		cancels: make(map[string]context.CancelFunc),
	}
}

func (p *Pool) Start(appName string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if _, exists := p.workers[appName]; exists {
		return fmt.Errorf("worker already running for %s", appName)
	}

	adapter := app.Get(appName)
	if adapter == nil {
		return fmt.Errorf("unknown app: %s (available: %v)", appName, app.List())
	}

	ctx, cancel := context.WithCancel(context.Background())
	w := New(appName, adapter)
	if p.DefaultCooldown > 0 {
		w.Cooldown = p.DefaultCooldown
	}
	if p.DefaultResponseWait > 0 {
		w.ResponseWait = p.DefaultResponseWait
	}
	w.PromptPrefix = p.DefaultPromptPrefix
	w.setState(StateStarting)

	p.workers[appName] = w
	p.cancels[appName] = cancel

	go func() {
		log.Printf("[pool] starting worker for %s", appName)
		w.Start(ctx)
		p.mu.Lock()
		if p.workers[appName] == w {
			delete(p.workers, appName)
			delete(p.cancels, appName)
		}
		p.mu.Unlock()
		log.Printf("[pool] worker for %s stopped", appName)
	}()

	startupTimeout := p.StartupTimeout
	if startupTimeout <= 0 {
		startupTimeout = 5 * time.Second
	}
	startupTimer := time.NewTimer(startupTimeout)
	defer startupTimer.Stop()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	for {
		state := w.State()
		switch state {
		case StateStarting:
		case StateFailed:
			cancel()
			delete(p.workers, appName)
			delete(p.cancels, appName)
			return fmt.Errorf("worker for %s failed: %w", appName, w.LastError())
		default:
			return nil
		}

		select {
		case <-startupTimer.C:
			cancel()
			delete(p.workers, appName)
			delete(p.cancels, appName)
			return fmt.Errorf("worker for %s did not initialize within %s", appName, startupTimeout)
		case <-ticker.C:
		}
	}
}

func (p *Pool) Stop(appName string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	cancel, exists := p.cancels[appName]
	if !exists {
		return fmt.Errorf("no worker running for %s", appName)
	}
	cancel()
	return nil
}

func (p *Pool) StopAll() {
	p.mu.Lock()
	defer p.mu.Unlock()

	for name, cancel := range p.cancels {
		cancel()
		delete(p.cancels, name)
		delete(p.workers, name)
	}
}

func (p *Pool) Status(appName string) *Worker {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.workers[appName]
}

func (p *Pool) List() map[string]State {
	p.mu.Lock()
	defer p.mu.Unlock()

	states := make(map[string]State)
	for name, w := range p.workers {
		states[name] = w.State()
	}
	return states
}

func (p *Pool) Summary() []WorkerSummary {
	p.mu.Lock()
	defer p.mu.Unlock()

	summaries := make([]WorkerSummary, 0, len(p.workers))
	for name, w := range p.workers {
		s := WorkerSummary{
			App:      name,
			State:    w.State(),
			JobsDone: w.JobsDone(),
		}
		if w.LastError() != nil {
			s.LastError = w.LastError().Error()
		}
		summaries = append(summaries, s)
	}
	return summaries
}

type WorkerSummary struct {
	App       string
	State     State
	JobsDone  int
	LastError string
}
