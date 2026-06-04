package anthropic

import xorllm "github.com/earendil-works/xor/xor-llm"

// defaultAnthropicModels returns the built-in model definitions for
// Anthropic's Claude model family.
func defaultAnthropicModels() []xorllm.Model {
	return []xorllm.Model{
		{
			ID:               "claude-sonnet-4-20250514",
			DisplayName:      "Claude Sonnet 4",
			Description:      "Anthropic's Claude Sonnet 4 (v2) — best overall intelligence",
			MaxTokens:        8192,
			SupportsThinking: true,
			SupportsStreaming: true,
			SupportsTools:    true,
		},
		{
			ID:               "claude-opus-4-20250514",
			DisplayName:      "Claude Opus 4",
			Description:      "Anthropic's Claude Opus 4 — highest intelligence, slower",
			MaxTokens:        8192,
			SupportsThinking: true,
			SupportsStreaming: true,
			SupportsTools:    true,
		},
		{
			ID:               "claude-haiku-3-5-20241022",
			DisplayName:      "Claude Haiku 3.5",
			Description:      "Anthropic's Claude Haiku 3.5 — fastest, most affordable",
			MaxTokens:        8192,
			SupportsThinking: false,
			SupportsStreaming: true,
			SupportsTools:    true,
		},
		{
			ID:               "claude-opus-4-20250514-thinking",
			DisplayName:      "Claude Opus 4 (Extended Thinking)",
			Description:      "Claude Opus 4 with extended thinking enabled by default",
			MaxTokens:        8192,
			SupportsThinking: true,
			SupportsStreaming: true,
			SupportsTools:    true,
		},
	}
}
