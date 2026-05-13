package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/satvikshrivas/medula/pkg/config"
)

type ProviderType string

const (
	ProviderOpenAI    ProviderType = "openai"
	ProviderAnthropic ProviderType = "anthropic"
	ProviderOllama    ProviderType = "ollama"
)

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type CompletionResponse struct {
	Content string
	Model   string
	Usage   Usage
}

type Provider struct {
	config config.ProviderConfig
	client *http.Client
	mu     sync.Mutex
}

func NewProvider(cfg config.ProviderConfig) *Provider {
	return &Provider{
		config: cfg,
		client: &http.Client{Timeout: 60 * time.Second},
	}
}

func (p *Provider) Name() string {
	return p.config.Name
}

func (p *Provider) Config() config.ProviderConfig {
	return p.config
}

func (p *Provider) Complete(ctx context.Context, prompt string) (*CompletionResponse, error) {
	switch ProviderType(p.config.Type) {
	case ProviderOpenAI:
		return p.completeOpenAI(ctx, prompt)
	case ProviderAnthropic:
		return p.completeAnthropic(ctx, prompt)
	case ProviderOllama:
		return p.completeOllama(ctx, prompt)
	default:
		return nil, fmt.Errorf("unsupported provider type: %s", p.config.Type)
	}
}

func (p *Provider) completeOpenAI(ctx context.Context, prompt string) (*CompletionResponse, error) {
	baseURL := p.config.BaseURL
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}

	body := map[string]interface{}{
		"model": p.config.Model,
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.config.APIKey)

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == 429 {
		return nil, fmt.Errorf("rate limited (HTTP 429)")
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("API error (HTTP %d): %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Model string `json:"model"`
		Usage Usage  `json:"usage"`
	}

	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}

	if len(result.Choices) == 0 {
		return nil, fmt.Errorf("empty response from OpenAI")
	}

	return &CompletionResponse{
		Content: result.Choices[0].Message.Content,
		Model:   result.Model,
		Usage:   result.Usage,
	}, nil
}

func (p *Provider) completeAnthropic(ctx context.Context, prompt string) (*CompletionResponse, error) {
	baseURL := p.config.BaseURL
	if baseURL == "" {
		baseURL = "https://api.anthropic.com/v1"
	}

	model := p.config.Model
	if model == "" {
		model = "claude-sonnet-4-20250514"
	}

	body := map[string]interface{}{
		"model":      model,
		"max_tokens": 4096,
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", baseURL+"/messages", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", p.config.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == 429 {
		return nil, fmt.Errorf("rate limited (HTTP 429)")
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("API error (HTTP %d): %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		Model string `json:"model"`
		Usage Usage  `json:"usage"`
	}

	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}

	if len(result.Content) == 0 {
		return nil, fmt.Errorf("empty response from Anthropic")
	}

	return &CompletionResponse{
		Content: result.Content[0].Text,
		Model:   result.Model,
		Usage:   result.Usage,
	}, nil
}

func (p *Provider) completeOllama(ctx context.Context, prompt string) (*CompletionResponse, error) {
	baseURL := p.config.BaseURL
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}

	body := map[string]interface{}{
		"model":  p.config.Model,
		"prompt": prompt,
		"stream": false,
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", baseURL+"/api/generate", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("Ollama error (HTTP %d): %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Response string `json:"response"`
		Model    string `json:"model"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}

	return &CompletionResponse{
		Content: result.Response,
		Model:   result.Model,
		Usage:   Usage{},
	}, nil
}

type Router struct {
	providers []*Provider
	mu        sync.RWMutex
}

func NewRouter() *Router {
	return &Router{
		providers: make([]*Provider, 0),
	}
}

func (r *Router) AddProvider(p *Provider) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providers = append(r.providers, p)
}

func (r *Router) SelectProvider(task string) *Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if len(r.providers) == 0 {
		return nil
	}

	simple := isSimpleTask(task)
	var best *Provider
	bestPriority := -1

	for _, p := range r.providers {
		if simple && p.Config().Type == string(ProviderOllama) {
			return p
		}
		if p.Config().Priority > bestPriority {
			best = p
			bestPriority = p.Config().Priority
		}
	}

	return best
}

func (r *Router) GetProvider(name string) *Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, p := range r.providers {
		if p.Name() == name {
			return p
		}
	}
	return nil
}

func (r *Router) Providers() []*Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]*Provider, len(r.providers))
	copy(result, r.providers)
	return result
}

func isSimpleTask(task string) bool {
	simpleKeywords := []string{
		"translate", "summarize", "format", "convert",
		"spelling", "grammar", "short", "quick",
	}
	lower := strings.ToLower(task)
	for _, kw := range simpleKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return len(task) < 100
}
