package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/satvikshrivas/medula/pkg/config"
)

var providerCmd = &cobra.Command{
	Use:   "provider",
	Short: "Manage AI provider connections",
}

var providerAddCmd = &cobra.Command{
	Use:   "add <name>",
	Short: "Add or update an AI provider",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		providerType, _ := cmd.Flags().GetString("type")
		apiKey, _ := cmd.Flags().GetString("api-key")
		model, _ := cmd.Flags().GetString("model")
		baseURL, _ := cmd.Flags().GetString("base-url")
		priority, _ := cmd.Flags().GetInt("priority")
		rateLimit, _ := cmd.Flags().GetInt("rate-limit")

		providerType = strings.ToLower(providerType)

		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		validTypes := map[string]bool{"openai": true, "anthropic": true, "ollama": true}
		if !validTypes[providerType] {
			return fmt.Errorf("invalid type %q: must be openai, anthropic, or ollama", providerType)
		}

		if providerType != "ollama" && apiKey == "" {
			fmt.Println("  ⚠ Warning: no API key provided. Set one with --api-key or env vars.")
		}

		pc := config.ProviderConfig{
			Name:      name,
			Type:      providerType,
			APIKey:    apiKey,
			Model:     model,
			BaseURL:   baseURL,
			Priority:  priority,
			RateLimit: rateLimit,
		}

		cfg.AddProvider(pc)
		if err := cfg.Save(); err != nil {
			return fmt.Errorf("save config: %w", err)
		}

		fmt.Printf("✓ Provider %q added (%s)\n", name, providerType)
		if model != "" {
			fmt.Printf("  Model: %s\n", model)
		}

		return nil
	},
}

var providerListCmd = &cobra.Command{
	Use:   "list",
	Short: "List configured AI providers",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		if len(cfg.Providers) == 0 {
			fmt.Println("  No providers configured.")
			fmt.Println("  Add one with: medula provider add my-provider --type openai --api-key sk-...")
			return nil
		}

		fmt.Println("  Configured providers:")
		for _, p := range cfg.Providers {
			keyHint := ""
			if p.APIKey != "" {
				if len(p.APIKey) > 8 {
					keyHint = p.APIKey[:8] + "..."
				} else {
					keyHint = "set"
				}
			} else {
				keyHint = "not set"
			}

			fmt.Printf("  • %s\n", p.Name)
			fmt.Printf("    Type:     %s\n", p.Type)
			fmt.Printf("    Model:    %s\n", p.Model)
			fmt.Printf("    API Key:  %s\n", keyHint)
			fmt.Printf("    Priority: %d\n", p.Priority)
			if p.BaseURL != "" {
				fmt.Printf("    Base URL: %s\n", p.BaseURL)
			}
			fmt.Println()
		}

		return nil
	},
}

var providerRemoveCmd = &cobra.Command{
	Use:   "remove <name>",
	Short: "Remove an AI provider",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		found := false
		for i, p := range cfg.Providers {
			if p.Name == name {
				cfg.Providers = append(cfg.Providers[:i], cfg.Providers[i+1:]...)
				found = true
				break
			}
		}

		if !found {
			return fmt.Errorf("provider %q not found", name)
		}

		if err := cfg.Save(); err != nil {
			return fmt.Errorf("save config: %w", err)
		}

		fmt.Printf("✓ Provider %q removed\n", name)
		return nil
	},
}

func init() {
	providerCmd.AddCommand(providerAddCmd)
	providerCmd.AddCommand(providerListCmd)
	providerCmd.AddCommand(providerRemoveCmd)

	providerAddCmd.Flags().StringP("type", "t", "openai", "Provider type (openai, anthropic, ollama)")
	providerAddCmd.Flags().StringP("api-key", "k", "", "API key")
	providerAddCmd.Flags().StringP("model", "m", "", "Model name")
	providerAddCmd.Flags().String("base-url", "", "Custom base URL (optional)")
	providerAddCmd.Flags().IntP("priority", "p", 0, "Priority (higher = preferred)")
	providerAddCmd.Flags().Int("rate-limit", 60, "Requests per minute limit")

	rootCmd.AddCommand(providerCmd)
}
