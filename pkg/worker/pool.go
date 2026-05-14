package worker

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/satvikshrivas/medula/pkg/app"
)

type Pool struct {
	mu                  sync.Mutex
	workers             map[string]*Worker
	cancels             map[string]context.CancelFunc
	DefaultCooldown     time.Duration
	DefaultResponseWait time.Duration
	DefaultMaxQRetries  int
	DefaultPromptPrefix string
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
	if p.DefaultMaxQRetries > 0 {
		w.MaxQuestionRetries = p.DefaultMaxQRetries
	}
	if p.DefaultPromptPrefix != "" {
		w.PromptPrefix = p.DefaultPromptPrefix
	}

	p.workers[appName] = w
	p.cancels[appName] = cancel

	go func() {
		log.Printf("[pool] starting worker for %s", appName)
		w.Start(ctx)
		p.mu.Lock()
		delete(p.workers, appName)
		delete(p.cancels, appName)
		p.mu.Unlock()
		log.Printf("[pool] worker for %s stopped", appName)
	}()

	for w.State() == StateStarting {
		time.Sleep(50 * time.Millisecond)
	}
	if w.State() == StateFailed {
		cancel()
		delete(p.workers, appName)
		delete(p.cancels, appName)
		return fmt.Errorf("worker for %s failed: %w", appName, w.LastError())
	}

	return nil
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
