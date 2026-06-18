package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	xorllm "github.com/earendil-works/xor/xor-llm"
	"github.com/earendil-works/xor/xor-llm/opencodego"
	xoragent "github.com/earendil-works/xor/xor-agent"
	agentcontext "github.com/earendil-works/xor/xor-agent/context"
	"github.com/earendil-works/xor/xor-agent/prompts"
	"github.com/earendil-works/xor/xor-agent/skills"
	"github.com/earendil-works/xor/xor-agent/session"
	"github.com/earendil-works/xor/xor-agent/tools"
	"github.com/earendil-works/xor/xor-cli/modes"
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

	// Determine mode.
	// Modes: auto (default, picks tui or prompt), tui, prompt, json, rpc.
	mode := flags.Mode
	modeSet := flags.ModeSet
	hasPrompt := flags.Prompt != "" || flagNArg > 0

	// Non-standard modes (json, rpc) are always explicit — no auto-detection.
	explicitNonPromptMode := modeSet && mode != "auto" && mode != "prompt"

	// If --mode=prompt but no prompt, flag the error.
	if mode == "prompt" && !hasPrompt && !explicitNonPromptMode {
		fmt.Fprintln(os.Stderr, "xor: --mode=prompt requires -p or a prompt argument")
		os.Exit(1)
	}

	// Phase 1b: Collect @file context from arguments like @filename.
	// These must be collected BEFORE building the prompt so they are not
	// treated as positional prompt words.
	fileContext := collectFileContext()

	// Phase 1c: Pipe input detection.
	// Read stdin when it is not a terminal (e.g., cat file | xor -p "...").
	// This is only used for prompt, json, and auto modes; tui and rpc handle
	// stdin differently (tui needs a terminal, rpc uses stdin for its protocol).
	var pipedInput string
	if mode == "prompt" || mode == "json" || mode == "auto" {
		stat, _ := os.Stdin.Stat()
		if (stat.Mode() & os.ModeCharDevice) == 0 {
			data, err := io.ReadAll(os.Stdin)
			if err == nil && len(data) > 0 {
				pipedInput = string(data)
			}
		}
	}

	// Phase 1d: Resolve prompt from -p flag or positional args.
	// Positional args that are @file references are excluded from the prompt.
	prompt := flags.Prompt
	if prompt == "" && flagNArg > 0 {
		var posParts []string
		for i := 0; i < flagNArg; i++ {
			if a := flagArg(i); !isAtFileArg(a) {
				posParts = append(posParts, a)
			}
		}
		prompt = strings.Join(posParts, " ")
	}

	// Default mode: TUI when no prompt provided, prompt when prompt provided.
	// Pipe input forces prompt mode (TUI needs a real terminal).
	if !modeSet || mode == "auto" {
		if hasPrompt || pipedInput != "" {
			mode = "prompt"
		} else {
			mode = "tui"
		}
	}

	// Phase 1e: Assemble final prompt.
	// Order: @file context → piped input → explicit prompt (or default instruction).
	// Each section is separated by a blank line.
	{
		var parts []string
		if fileContext != "" {
			parts = append(parts, fileContext)
		}
		if pipedInput != "" {
			parts = append(parts, pipedInput)
		}
		if prompt != "" {
			parts = append(parts, prompt)
		} else if pipedInput != "" {
			parts = append(parts, "Process the above content.")
		}
		prompt = strings.Join(parts, "\n\n")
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
		if apiKey == "" && (mode == "prompt" || mode == "json" || mode == "rpc") {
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

	// Handle --list-models flag: query provider and exit.
	if flags.ListModels {
		HandleListModels(provider, flags.Provider)
		os.Exit(0)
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
		Thinking:     xorllm.ThinkingLevel(cfg.Agent.Thinking),
		Verbose:      cfg.Verbose,
		// Resource loaders — discovery runs on first prompt.
		// Plan 011 surfaces the discovered lists in the TUI welcome.
		Skills:  skills.NewSkillLoader(),
		Context: agentcontext.NewContextFileLoader(),
		Prompts: prompts.NewPromptLoader(),
	})

	// Phase 5: Session handling.
	validateSessionFlags(flags)

	var activeSession *session.Session
	var store *session.JSONLStore
	if !flags.NoSession {
		store = session.NewJSONLStore(cfg.Session.Dir)
		// For RPC mode, we create the store but don't open a session here
		// — RPC manages sessions internally through its protocol.
		if mode != "rpc" {
			activeSession = handleSessionCommands(store, flags)
			if activeSession != nil {
				for _, m := range activeSession.Messages() {
					agent.AppendMessages(m)
				}
			}
		}
	}

	// Phase 6: Fetch available models for TUI mode (model cycling).
	var availableModels []xorllm.Model
	if mode == "tui" {
		if models, err := provider.Models(context.Background()); err == nil {
			availableModels = models
		}
	}

	// Phase 7: Dispatch to mode.
	switch mode {
	case "tui":
		cwd, _ := os.Getwd()
		// Populate the loader caches so the TUI welcome screen can
		// show the discovered skills/context files/prompt templates
		// at startup (Plan 011). Best-effort — errors are ignored.
		agent.RefreshDiscoveries()
		err := tui.Run(tui.RunOptions{
			Agent:                 agent,
			ModelName:             model,
			Thinking:              xorllm.ThinkingLevel(cfg.Agent.Thinking),
			CWD:                   cwd,
			ThemeName:             flags.Theme,
			Models:                availableModels,
			LoadedSkills:          agent.LoadedSkills(),
			LoadedContextFiles:    agent.LoadedContextFiles(),
			LoadedPromptTemplates: agent.LoadedPromptTemplates(),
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

	case "json":
		if prompt == "" {
			fmt.Fprintln(os.Stderr, "xor: --mode=json requires a prompt via -p, pipe, or @file")
			os.Exit(1)
		}
		if err := modes.RunJSON(agent, prompt, activeSession); err != nil {
			fmt.Fprintf(os.Stderr, "xor: json mode error: %v\n", err)
			os.Exit(1)
		}

	case "rpc":
		if store == nil {
			fmt.Fprintln(os.Stderr, "xor: --mode=rpc requires session storage (remove --no-session)")
			os.Exit(1)
		}
		if err := modes.RunRPC(agent, store); err != nil {
			fmt.Fprintf(os.Stderr, "xor: rpc mode error: %v\n", err)
			os.Exit(1)
		}

	default:
		fmt.Fprintf(os.Stderr, "xor: unknown mode %q\n", mode)
		fmt.Fprintf(os.Stderr, "  Available modes: tui, prompt, json, rpc\n")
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
