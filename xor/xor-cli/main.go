package main

import (
	"context"
	"fmt"
	"os"

	xorllm "github.com/earendil-works/xor/xor-llm"
	"github.com/earendil-works/xor/xor-llm/opencodego"
	xoragent "github.com/earendil-works/xor/xor-agent"
	"github.com/earendil-works/xor/xor-agent/tools"
	"github.com/earendil-works/xor/xor-cli/tui"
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

	// Determine mode: TUI (interactive) or one-shot prompt.
	// - If --mode=tui is set, always launch TUI.
	// - If -p or a positional prompt argument is provided, run one-shot.
	// - Otherwise, launch TUI as the default.
	mode := flags.Mode
	modeSet := flags.ModeSet
	hasPrompt := flags.Prompt != "" || flagNArg > 0

	// If --mode=prompt but no prompt, flag the error.
	if mode == "prompt" && !hasPrompt {
		fmt.Fprintln(os.Stderr, "xor: --mode=prompt requires -p or a prompt argument")
		os.Exit(1)
	}

	// Resolve prompt from flag or positional argument.
	prompt := flags.Prompt
	if prompt == "" && flagNArg > 0 {
		prompt = flagArg(0)
	}

	// Default mode: TUI when no prompt provided, prompt when prompt provided.
	if !modeSet {
		if hasPrompt {
			mode = "prompt"
		} else {
			mode = "tui"
		}
	}

	// Phase 2: Load configuration.
	cfg, err := LoadConfig(flags)
	if err != nil {
		fmt.Fprintf(os.Stderr, "xor: config error: %v\n", err)
		os.Exit(1)
	}

	// Phase 3: Validate config and resolve provider.
	providerName := cfg.Provider
	providerCfg := cfg.ProviderActiveConfig()

	var apiKey string
	if providerCfg != nil && providerCfg.APIKey != "" {
		apiKey = providerCfg.APIKey
	}

	// Build the provider instance.
	var provider xorllm.Provider

	switch providerName {
	case "opencode-go", "opencodego":
		if apiKey == "" {
			apiKey = opencodego.GetAPIKey()
		}
		if apiKey == "" && mode == "prompt" {
			fmt.Fprintln(os.Stderr,
				"No API key found for OpenCode Go provider.")
			fmt.Fprintln(os.Stderr,
				"Set it in ~/.xor/config.yaml, export OPENCODE_GO_API_KEY, or use --provider.")
			os.Exit(1)
		}
		if apiKey == "" && mode == "tui" {
			// For TUI mode, warn but don't exit — user can configure later.
			fmt.Fprintln(os.Stderr,
				"Warning: No API key found for OpenCode Go.")
			fmt.Fprintln(os.Stderr,
				"Set OPENCODE_GO_API_KEY or configure ~/.xor/config.yaml")
			// Continue — the TUI will show error on first attempt.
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
	agentMaxTokens := cfg.Agent.MaxTokens
	if agentMaxTokens == 0 {
		agentMaxTokens = cfg.MaxTokens
	}
	if agentMaxTokens == 0 {
		agentMaxTokens = 16384
	}

	model := cfg.Model
	if flags.Model != "" {
		model = flags.Model
	}

	defaultTools := []tools.ToolDefinition{
		tools.ReadTool(),
		tools.BashTool(),
		tools.GrepTool(),
	}

	agent := xoragent.NewAgent(xoragent.AgentConfig{
		Provider:     provider,
		Model:        model,
		MaxTokens:    agentMaxTokens,
		Tools:        defaultTools,
		SystemPrompt: cfg.Agent.SystemPrompt,
		Verbose:      cfg.Verbose,
	})

	// Phase 5: Dispatch to mode.
	switch mode {
	case "tui":
		cwd, _ := os.Getwd()
		err := tui.Run(tui.RunOptions{
			Agent:     agent,
			ModelName: model,
			CWD:       cwd,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "xor: tui error: %v\n", err)
			os.Exit(1)
		}

	case "prompt":
		if prompt == "" {
			fmt.Fprintln(os.Stderr, "xor: no prompt provided")
			fmt.Fprintln(os.Stderr, "Usage: xor -p \"your prompt here\"")
			os.Exit(1)
		}
		ctx := context.Background()
		resp, err := agent.Prompt(ctx, prompt)
		if err != nil {
			fmt.Fprintf(os.Stderr, "xor: error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(resp.Text())

	default:
		fmt.Fprintf(os.Stderr, "xor: unknown mode %q (use 'tui' or 'prompt')\n", mode)
		os.Exit(1)
	}
}

// flagNArg and flagArg provide access to flag.Args() after flag.Parse().
// They are package-level variables set by ParseFlags.
var flagNArg int
var flagArgs []string

func flagArg(i int) string {
	if i >= 0 && i < len(flagArgs) {
		return flagArgs[i]
	}
	return ""
}
