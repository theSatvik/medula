package app

import "sync"

var (
	mu       sync.RWMutex
	registry = map[string]func() Adapter{}
)

func Register(name string, factory func() Adapter) {
	mu.Lock()
	registry[name] = factory
	mu.Unlock()
}

func Get(name string) Adapter {
	mu.RLock()
	factory, ok := registry[name]
	mu.RUnlock()
	if !ok {
		return nil
	}
	return factory()
}

func List() []string {
	mu.RLock()
	defer mu.RUnlock()
	names := make([]string, 0, len(registry))
	for n := range registry {
		names = append(names, n)
	}
	return names
}

func init() {
	Register("claude", func() Adapter { return &ClaudeDesktop{} })
	Register("claudex", func() Adapter { return &ClaudexDesktop{} })
	Register("perplexity", func() Adapter { return &PerplexityDesktop{} })
	Register("codex", func() Adapter { return &CodexDesktop{} })
	Register("opencode", func() Adapter { return &OpenCodeDesktop{} })
}
