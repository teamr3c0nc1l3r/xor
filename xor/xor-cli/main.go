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
	flags := ParseFlags()

	// Handle version flag.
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

	// Validate API key before creating the provider.
	apiKey := opencodego.GetAPIKey()
	if apiKey == "" {
		fmt.Fprintln(os.Stderr, "OPENCODE_GO_API_KEY environment variable not set.")
		fmt.Fprintln(os.Stderr, "Get an API key from https://opencode.ai and export it:")
		fmt.Fprintln(os.Stderr, "  export OPENCODE_GO_API_KEY=your-key-here")
		os.Exit(1)
	}

	// Create the OpenCode Go provider.
	provider := opencodego.New("opencodego", xorllm.ProviderConfig{},
		opencodego.WithAPIKey(apiKey),
	)

	// Register default tools.
	defaultTools := []tools.ToolDefinition{
		tools.ReadTool(),
		tools.BashTool(),
		tools.GrepTool(),
	}

	// Create the agent.
	agent := xoragent.NewAgent(xoragent.AgentConfig{
		Provider: provider,
		Model:    flags.Model,
		Tools:    defaultTools,
		Verbose:  flags.Verbose,
	})

	// Run the agent.
	ctx := context.Background()
	resp, err := agent.Prompt(ctx, flags.Prompt)
	if err != nil {
		fmt.Fprintf(os.Stderr, "xor: error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println(resp.Text())
}
