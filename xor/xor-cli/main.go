package main

import (
	"context"
	"fmt"
	"os"

	xorllm "github.com/earendil-works/xor/xor-llm"
	"github.com/earendil-works/xor/xor-llm/opencodego"
	xoragent "github.com/earendil-works/xor/xor-agent"
	"github.com/earendil-works/xor/xor-agent/tools"
)

const version = "0.1.0"

func main() {
	// Phase 1: Parse CLI flags.
	flags := ParseFlags()

	// Handle version flag early.
	if flags.Version {
		fmt.Println("xor version", version)
		os.Exit(0)
	}

	// Require a prompt.
	if flags.Prompt == "" {
		fmt.Fprintln(os.Stderr, "xor: no prompt provided")
		fmt.Fprintln(os.Stderr, "Usage: xor -p \"your prompt here\"")
		os.Exit(1)
	}

	// Phase 2: Load configuration.
	cfg, err := LoadConfig(flags)
	if err != nil {
		fmt.Fprintf(os.Stderr, "xor: config error: %v\n", err)
		os.Exit(1)
	}

	// Phase 3: Validate config and resolve provider.

	// Determine which provider to use.
	providerName := cfg.Provider
	providerCfg := cfg.ProviderActiveConfig()

	// Resolve API key: config providers map → env vars.
	var apiKey string
	if providerCfg != nil && providerCfg.APIKey != "" {
		apiKey = providerCfg.APIKey
	}

	// Build the provider instance.
	// Currently supported: "opencode-go". Future providers dispatch here.
	var provider xorllm.Provider

	switch providerName {
	case "opencode-go", "opencodego":
		// If no API key from config, fall back to env vars.
		if apiKey == "" {
			apiKey = opencodego.GetAPIKey()
		}
		if apiKey == "" {
			fmt.Fprintln(os.Stderr,
				"No API key found for OpenCode Go provider.")
			fmt.Fprintln(os.Stderr,
				"Set it in ~/.xor/config.yaml, export OPENCODE_GO_API_KEY, or use --provider.")
			os.Exit(1)
		}

		opts := []opencodego.Option{
			opencodego.WithAPIKey(apiKey),
		}
		var baseURL string
		if providerCfg != nil {
			if providerCfg.BaseURL != "" {
				opts = append(opts, opencodego.WithBaseURL(providerCfg.BaseURL))
			}
			baseURL = providerCfg.BaseURL
		}

		provider = opencodego.New(providerName, xorllm.ProviderConfig{
			APIKey:  apiKey,
			BaseURL: baseURL,
		}, opts...)

	default:
		fmt.Fprintf(os.Stderr, "xor: unknown provider %q\n", providerName)
		fmt.Fprintf(os.Stderr, "  Available: opencode-go (default)\n")
		os.Exit(1)
	}

	// Phase 4: Build agent config.

	// Resolve agent max tokens: flag override → config agent section → global maxTokens.
	agentMaxTokens := cfg.Agent.MaxTokens
	if agentMaxTokens == 0 {
		agentMaxTokens = cfg.MaxTokens
	}
	if agentMaxTokens == 0 {
		agentMaxTokens = 16384
	}

	// Resolve model: flag override → config model.
	model := cfg.Model
	if flags.Model != "" {
		model = flags.Model
	}

	// Register default tools.
	defaultTools := []tools.ToolDefinition{
		tools.ReadTool(),
		tools.BashTool(),
		tools.GrepTool(),
	}

	// Create the agent.
	agent := xoragent.NewAgent(xoragent.AgentConfig{
		Provider:     provider,
		Model:        model,
		MaxTokens:    agentMaxTokens,
		Tools:        defaultTools,
		SystemPrompt: cfg.Agent.SystemPrompt,
		Verbose:      cfg.Verbose,
	})

	// Phase 5: Run the agent.
	ctx := context.Background()
	resp, err := agent.Prompt(ctx, flags.Prompt)
	if err != nil {
		fmt.Fprintf(os.Stderr, "xor: error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println(resp.Text())
}
