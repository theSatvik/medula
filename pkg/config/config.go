package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type ProviderConfig struct {
	Name      string `yaml:"name"`
	Type      string `yaml:"type"`
	APIKey    string `yaml:"api_key"`
	Model     string `yaml:"model"`
	BaseURL   string `yaml:"base_url,omitempty"`
	Priority  int    `yaml:"priority"`
	RateLimit int    `yaml:"rate_limit"`
}

type KeeperConfig struct {
	Enabled bool   `yaml:"enabled"`
	Reason  string `yaml:"reason"`
}

type QueueConfig struct {
	MaxConcurrent int `yaml:"max_concurrent"`
}

type HealthConfig struct {
	IntervalSeconds int    `yaml:"interval_seconds"`
	WebhookURL      string `yaml:"webhook_url,omitempty"`
}

type Config struct {
	Providers []ProviderConfig `yaml:"providers"`
	Keeper    KeeperConfig     `yaml:"keeper"`
	Queue     QueueConfig      `yaml:"queue"`
	Health    HealthConfig     `yaml:"health"`
}

func DefaultConfig() *Config {
	return &Config{
		Providers: []ProviderConfig{},
		Keeper: KeeperConfig{
			Enabled: false,
			Reason:  "Medula session active",
		},
		Queue: QueueConfig{
			MaxConcurrent: 3,
		},
		Health: HealthConfig{
			IntervalSeconds: 60,
		},
	}
}

func ConfigDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "medula")
}

func ConfigPath() string {
	return filepath.Join(ConfigDir(), "config.yaml")
}

func Load() (*Config, error) {
	path := ConfigPath()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			cfg := DefaultConfig()
			if err := cfg.Save(); err != nil {
				return nil, fmt.Errorf("create default config: %w", err)
			}
			return cfg, nil
		}
		return nil, fmt.Errorf("read config: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	return &cfg, nil
}

func (c *Config) Save() error {
	dir := ConfigDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	data, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	if err := os.WriteFile(ConfigPath(), data, 0644); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

func (c *Config) AddProvider(p ProviderConfig) {
	for i, existing := range c.Providers {
		if existing.Name == p.Name {
			c.Providers[i] = p
			return
		}
	}
	c.Providers = append(c.Providers, p)
}
