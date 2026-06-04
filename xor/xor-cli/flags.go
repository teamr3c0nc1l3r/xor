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

	// Version requests printing the version string.
	Version bool

	// Verbose enables detailed agent logging.
	Verbose bool
}

// ParseFlags parses command-line flags and returns a CLIFlags struct.
// If the prompt is not provided via -p, the first positional argument is used.
func ParseFlags() CLIFlags {
	var flags CLIFlags

	flag.StringVar(&flags.Prompt, "p", "", "Prompt text (the user message for the agent)")
	flag.StringVar(&flags.Model, "model", "deepseek-v4-flash", "Model ID to use for completions")
	flag.BoolVar(&flags.Version, "v", false, "Show version and exit")
	flag.BoolVar(&flags.Verbose, "verbose", false, "Enable verbose agent logging")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: xor [flags] [prompt]\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	// Fallback: use first positional argument as prompt.
	if flags.Prompt == "" && flag.NArg() > 0 {
		flags.Prompt = flag.Arg(0)
	}

	return flags
}
