package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	xorllm "github.com/earendil-works/xor/xor-llm"
)

// HandleListModels queries models from the provider and prints them as a
// formatted table: ID | Provider | Context | Tools | Thinking.
//
// If filterProvider is non-empty, only models whose Provider field matches
// (case-insensitive) are shown.
func HandleListModels(provider xorllm.Provider, filterProvider string) {
	ctx := context.Background()
	models, err := provider.Models(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "xor: error fetching models: %v\n", err)
		os.Exit(1)
	}

	// Filter by provider if requested.
	if filterProvider != "" {
		var filtered []xorllm.Model
		for _, m := range models {
			if strings.EqualFold(m.Provider, filterProvider) {
				filtered = append(filtered, m)
			}
		}
		models = filtered
	}

	if len(models) == 0 {
		fmt.Println("No models found.")
		return
	}

	// Compute column widths dynamically so the table looks good regardless
	// of model ID lengths.
	maxID := len("ID")
	maxProv := len("Provider")
	for _, m := range models {
		if len(m.ID) > maxID {
			maxID = len(m.ID)
		}
		if len(m.Provider) > maxProv {
			maxProv = len(m.Provider)
		}
	}
	// Give some breathing room.
	idWidth := maxID + 2
	provWidth := maxProv + 2
	if idWidth < 20 {
		idWidth = 20
	}
	if provWidth < 12 {
		provWidth = 12
	}

	// Header format.
	headerFmt := fmt.Sprintf("%%-%ds %%-%ds %%-10s %%-8s %%-10s\n", idWidth, provWidth)
	sepLen := idWidth + provWidth + 10 + 8 + 10 + 4 // +4 for spaces
	sep := strings.Repeat("─", sepLen)

	fmt.Printf(headerFmt, "ID", "Provider", "Context", "Tools", "Thinking")
	fmt.Println(sep)

	for _, m := range models {
		contextStr := fmt.Sprintf("%dK", m.MaxTokens/1024)
		if m.MaxTokens == 0 {
			contextStr = "?"
		}
		toolsStr := "✓"
		if !m.SupportsTools {
			toolsStr = "✗"
		}
		thinkingStr := "✓"
		if !m.SupportsThinking {
			thinkingStr = "✗"
		}

		fmt.Printf(headerFmt,
			m.ID,
			m.Provider,
			contextStr,
			toolsStr,
			thinkingStr,
		)
	}
}
