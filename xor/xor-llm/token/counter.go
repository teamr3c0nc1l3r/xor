package token

import (
	"strings"
	"unicode/utf8"

	xorllm "github.com/earendil-works/xor/xor-llm"
)

// Counter provides approximate token counting for LLM text.
//
// The counter uses a simple heuristic (~4 characters per token for English,
// with adjustments for whitespace). This is suitable for estimation and
// budgeting but NOT for exact billing. For production use with a specific
// tokenizer, integrate a proper tokenization library (e.g., tiktoken).
//
// Supported encoding names: "cl100k" (default for Claude, GPT-4, GPT-3.5),
// "p50k" (GPT-3, code models), "r50k" (GPT-2, older models).
// The encoding name is currently advisory — all use the same heuristic.
type Counter struct {
	encoding string
}

// NewCounter creates a new token counter. If no encoding is specified,
// "cl100k" is used as the default.
func NewCounter(encoding ...string) *Counter {
	enc := "cl100k"
	if len(encoding) > 0 && encoding[0] != "" {
		enc = encoding[0]
	}
	return &Counter{encoding: enc}
}

// Encoding returns the configured encoding name.
func (c *Counter) Encoding() string { return c.encoding }

// Count estimates the number of tokens in the given text.
//
// Uses a heuristic: rune_count / 4 + whitespace_penalty + 1.
// This approximates common English tokenizer behavior.
func (c *Counter) Count(text string) int {
	if text == "" {
		return 0
	}

	runeCount := utf8.RuneCountInString(text)
	if runeCount == 0 {
		return 0
	}

	// Whitespace adds overhead (spaces and newlines often become separate tokens).
	spaces := strings.Count(text, " ")
	newlines := strings.Count(text, "\n")

	// Heuristic: ~4 chars per token + whitespace overhead.
	estimated := runeCount/4 + spaces/3 + newlines/2 + 1
	if estimated < 1 {
		return 1
	}
	return estimated
}

// CountMessages estimates the total tokens in a conversation.
// Adds per-message overhead (4 tokens) and per-reply overhead (3 tokens).
func (c *Counter) CountMessages(msgs []xorllm.Message) int {
	total := 0
	for _, msg := range msgs {
		total += 4 // Per-message formatting overhead
		total += c.Count(string(msg.Role))
		for _, block := range msg.Content {
			switch block.Type {
			case xorllm.ContentText:
				total += c.Count(block.Text)
			case xorllm.ContentToolUse:
				total += c.Count(block.ToolName)
				if len(block.Input) > 0 {
					total += len(block.Input) / 3 // Rough JSON token estimate
				}
			case xorllm.ContentToolResult:
				if len(block.Content) > 0 {
					total += len(block.Content) / 3
				}
			case xorllm.ContentThinking:
				total += c.Count(block.Thinking)
			}
		}
	}
	total += 3 // Per-reply overhead
	if total < 0 {
		total = 0
	}
	return total
}
