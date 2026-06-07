package main

import (
	"flag"
	"fmt"
	"os"
)

// CLIFlags holds all parsed command-line flags for xor.
type CLIFlags struct {
	// Prompt is the user's message to the agent.
	Prompt string

	// Model is the LLM model identifier.
	Model string

	// Provider overrides the configured provider name.
	Provider string

	// Mode selects the operation mode: "auto", "tui", or "prompt".
	// "auto" (default) launches TUI when no prompt is given, one-shot otherwise.
	Mode    string
	ModeSet bool

	// MaxTokens overrides the max tokens for completions.
	// MaxTokensSet is true when --max-tokens was explicitly provided.
	MaxTokens      int
	MaxTokensSet   bool

	// Temperature overrides the model temperature.
	// TemperatureSet is true when --temperature was explicitly provided.
	Temperature    float64
	TemperatureSet bool

	// SessionDir overrides the session storage directory.
	SessionDir string

	// SystemPrompt overrides the agent system prompt.
	SystemPrompt string

	// Theme overrides the TUI theme name.
	Theme string

	// ConfigPath points to an explicit config file.
	ConfigPath string

	// Version requests printing the version string.
	Version bool

	// Verbose enables detailed agent logging.
	Verbose bool

	// Resume enables interactive session picker (list recent, choose one).
	Resume bool

	// Continue resumes the most recent session automatically.
	Continue bool

	// SessionID opens a specific session by ID.
	SessionID string

	// ForkID forks a new session from an existing one by ID.
	ForkID string

	// NoSession disables session persistence (ephemeral mode).
	NoSession bool

	// ListSessions lists all recent sessions and exits.
	ListSessions bool

	// ListModels lists all available models from the active provider and exits.
	ListModels bool
}

// ParseFlags parses command-line flags and returns a CLIFlags struct.
// If the prompt is not provided via -p, the first positional argument is used.
//
// Note: some flags use a custom flag.FlagSet to support "set" tracking.
// MaxTokens and Temperature use a helper pattern to detect explicit vs. default.
func ParseFlags() CLIFlags {
	var flags CLIFlags

	// Standard flags.
	flag.StringVar(&flags.Prompt, "p", "", "Prompt text (the user message for the agent)")
	flag.StringVar(&flags.Model, "model", "", "Model ID to use (overrides config)")
	flag.StringVar(&flags.Provider, "provider", "", "Provider name to use (overrides config)")
	flag.StringVar(&flags.Mode, "mode", "auto",
		"Operation mode: 'auto' (default), 'tui', 'prompt', 'json', or 'rpc'")
	flag.StringVar(&flags.Theme, "theme", "",
		"TUI theme name (loaded from ~/.xor/themes/<name>.json)")
	flag.BoolVar(&flags.Version, "v", false, "Show version and exit")
	flag.BoolVar(&flags.Verbose, "verbose", false, "Enable verbose agent logging")
	flag.StringVar(&flags.ConfigPath, "config", "", "Path to config file (overrides .xor/config.yaml)")
	flag.StringVar(&flags.SessionDir, "session-dir", "", "Session storage directory (overrides config)")
	flag.StringVar(&flags.SystemPrompt, "system-prompt", "", "Custom system prompt (overrides config)")

	// Session flags.
	flag.BoolVar(&flags.Resume, "resume", false, "Interactive session picker")
	flag.BoolVar(&flags.Resume, "r", false, "Interactive session picker (shorthand)")
	flag.BoolVar(&flags.Continue, "continue", false, "Continue the most recent session")
	flag.BoolVar(&flags.Continue, "c", false, "Continue the most recent session (shorthand)")
	flag.StringVar(&flags.SessionID, "session", "", "Open a specific session by ID")
	flag.StringVar(&flags.ForkID, "fork", "", "Fork a new session from an existing one")
	flag.BoolVar(&flags.NoSession, "no-session", false, "Ephemeral mode (no persistence)")
	flag.BoolVar(&flags.ListSessions, "list-sessions", false, "List all recent sessions and exit")
	flag.BoolVar(&flags.ListModels, "list-models", false, "List all available models and exit")

	// Flags with explicit-set detection.
	flag.IntVar(&flags.MaxTokens, "max-tokens", 0,
		"Maximum tokens per LLM call (overrides config)")
	flag.Float64Var(&flags.Temperature, "temperature", 0,
		"Model temperature 0.0-2.0 (overrides config)")

	// Store the original flag.FlagSet to query after parsing.
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: xor [flags] [prompt]\n\n")
		fmt.Fprintf(os.Stderr, "Configuration sources (later overrides earlier):\n")
		fmt.Fprintf(os.Stderr, "  1. Built-in defaults\n")
		fmt.Fprintf(os.Stderr, "  2. ~/.xor/config.yaml (global)\n")
		fmt.Fprintf(os.Stderr, "  3. .xor/config.yaml (project-local)\n")
		fmt.Fprintf(os.Stderr, "  4. CLI flags (highest priority)\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	// Detect explicitly-set flags.
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "max-tokens":
			flags.MaxTokensSet = true
		case "temperature":
			flags.TemperatureSet = true
		case "mode":
			flags.ModeSet = true
		}
	})

	// Export flag.Args for main.go import.
	flagNArg = flag.NArg()
	flagArgs = flag.Args()

	// Fallback: use first positional argument as prompt.
	if flags.Prompt == "" && flag.NArg() > 0 {
		flags.Prompt = flag.Arg(0)
	}

	return flags
}
