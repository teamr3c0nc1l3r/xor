// Package xorllm provides core types and interfaces for the xor LLM abstraction layer.
// It defines provider-agnostic types for LLM requests, responses, streaming,
// tool calling, and thinking. All providers under xor-llm implement the Provider
// interface defined in this package.
package xorllm

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
)

// ---------------------------------------------------------------------------
// Role
// ---------------------------------------------------------------------------

// Role identifies the participant in a conversation message.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// ---------------------------------------------------------------------------
// Content block types
// ---------------------------------------------------------------------------

// ContentBlockType identifies the kind of content within a message.
type ContentBlockType string

const (
	ContentText       ContentBlockType = "text"
	ContentToolUse    ContentBlockType = "tool_use"
	ContentToolResult ContentBlockType = "tool_result"
	ContentThinking   ContentBlockType = "thinking"
)

// ContentBlock is a tagged union representing a single piece of content in a message.
// The Type field determines which other fields are populated.
type ContentBlock struct {
	// Type identifies the kind of content block.
	Type ContentBlockType `json:"type"`

	// --- Text (ContentText) ---

	// Text contains the text content for text-type blocks.
	Text string `json:"text,omitempty"`

	// --- Tool Use (ContentToolUse) ---

	// ToolUseID is a unique identifier for this tool invocation.
	ToolUseID string `json:"tool_use_id,omitempty"`

	// ToolName is the name of the tool being called (for ContentToolUse).
	ToolName string `json:"tool_name,omitempty"`

	// Input is the JSON-encoded arguments for the tool call (for ContentToolUse).
	Input json.RawMessage `json:"input,omitempty"`

	// --- Tool Result (ContentToolResult) ---

	// ToolResultToolUseID links this result to the corresponding tool use.
	ToolResultToolUseID string `json:"tool_result_tool_use_id,omitempty"`

	// Content holds the tool result payload as raw JSON (json.RawMessage).
	// This is always valid JSON: a JSON string for simple text results, or a
	// JSON array of content blocks for multi-block results (e.g., text + image).
	// Use ToolResultText() for simple string extraction.
	Content json.RawMessage `json:"content,omitempty"`

	// IsError indicates whether this tool result represents an error.
	IsError bool `json:"is_error,omitempty"`

	// --- Thinking (ContentThinking) ---

	// Thinking holds thinking/scratchpad text from providers that support it.
	Thinking string `json:"thinking,omitempty"`

	// Signature is a provider-specific cryptographic signature for thinking blocks.
	// Required when continuing a thinking turn in subsequent requests.
	Signature string `json:"signature,omitempty"`
}

// ToolResultText returns the tool result content as a plain string.
// It handles both JSON-encoded strings and text from the first text block
// in a content array. Returns empty string if no text content is found.
func (c *ContentBlock) ToolResultText() string {
	if c.Type != ContentToolResult || len(c.Content) == 0 {
		return ""
	}

	// Try direct JSON string first: "some text"
	var s string
	if err := json.Unmarshal(c.Content, &s); err == nil {
		return s
	}

	// Try array of content blocks: [{"type":"text","text":"..."}, ...]
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(c.Content, &blocks); err == nil {
		for _, b := range blocks {
			if b.Type == "text" {
				return b.Text
			}
		}
	}

	return ""
}

// ---------------------------------------------------------------------------
// Message
// ---------------------------------------------------------------------------

// Message represents a single message in a conversation.
// Each message has a role and zero or more content blocks.
type Message struct {
	Role    Role           `json:"role"`
	Content []ContentBlock `json:"content,omitempty"`
}

// NewTextMessage creates a Message with a single text content block.
func NewTextMessage(role Role, text string) Message {
	return Message{
		Role: role,
		Content: []ContentBlock{
			{Type: ContentText, Text: text},
		},
	}
}

// NewToolResultMessage creates a Message with a single tool result content block.
func NewToolResultMessage(toolUseID string, content json.RawMessage, isError bool) Message {
	return Message{
		Role: RoleTool,
		Content: []ContentBlock{
			{
				Type:               ContentToolResult,
				ToolResultToolUseID: toolUseID,
				Content:            content,
				IsError:            isError,
			},
		},
	}
}

// ---------------------------------------------------------------------------
// Tool definition
// ---------------------------------------------------------------------------

// Tool describes a function tool that the LLM can invoke.
type Tool struct {
	// Name is the tool's unique identifier.
	Name string `json:"name"`
	// Description explains what the tool does to the LLM.
	Description string `json:"description"`
	// InputSchema is a JSON Schema describing the expected parameters.
	InputSchema json.RawMessage `json:"input_schema"`
}

// ---------------------------------------------------------------------------
// Request
// ---------------------------------------------------------------------------

// Request encapsulates all parameters for an LLM completion request.
type Request struct {
	// Model is the model identifier (e.g., "claude-sonnet-4-20250514").
	Model string `json:"model"`
	// Messages is the conversation history.
	Messages []Message `json:"messages"`
	// System is a system-level prompt (provider-specific handling).
	System string `json:"system,omitempty"`
	// MaxTokens is the maximum number of tokens to generate.
	MaxTokens int `json:"max_tokens,omitempty"`
	// Temperature controls randomness (0.0-1.0). Nil means provider default.
	Temperature *float64 `json:"temperature,omitempty"`
	// TopP controls nucleus sampling. Nil means provider default.
	TopP *float64 `json:"top_p,omitempty"`
	// StopSequences are sequences that stop generation.
	StopSequences []string `json:"stop_sequences,omitempty"`
	// Tools available for the model to call.
	Tools []Tool `json:"tools,omitempty"`
	// Thinking configures extended thinking (if supported by the provider).
	Thinking *ThinkingConfig `json:"thinking,omitempty"`
	// Stream requests a streaming response when true.
	Stream bool `json:"stream,omitempty"`
	// Metadata carries provider-specific options.
	Metadata map[string]any `json:"metadata,omitempty"`
}

// ---------------------------------------------------------------------------
// Usage
// ---------------------------------------------------------------------------

// Usage reports token consumption for a completion.
type Usage struct {
	InputTokens         int `json:"input_tokens"`
	OutputTokens        int `json:"output_tokens"`
	CacheCreationTokens int `json:"cache_creation_tokens,omitempty"`
	CacheReadTokens     int `json:"cache_read_tokens,omitempty"`
	ThinkingTokens      int `json:"thinking_tokens,omitempty"`
}

// ---------------------------------------------------------------------------
// Response
// ---------------------------------------------------------------------------

// Response represents a complete (non-streaming) LLM response.
type Response struct {
	// ID is a unique identifier for this response.
	ID string `json:"id"`
	// Model is the model that generated the response.
	Model string `json:"model"`
	// Role is the assistant role.
	Role Role `json:"role"`
	// Content is the generated content blocks.
	Content []ContentBlock `json:"content"`
	// StopReason indicates why generation stopped.
	StopReason string `json:"stop_reason,omitempty"`
	// Usage reports token consumption.
	Usage Usage `json:"usage"`
}

// Text returns the concatenated text from all text-type content blocks.
func (r *Response) Text() string {
	var result string
	for _, block := range r.Content {
		if block.Type == ContentText {
			result += block.Text
		}
	}
	return result
}

// ToolCalls extracts all tool use blocks from the response.
func (r *Response) ToolCalls() []ToolCall {
	var calls []ToolCall
	for _, block := range r.Content {
		if block.Type == ContentToolUse {
			calls = append(calls, ToolCall{
				ID:        block.ToolUseID,
				Name:      block.ToolName,
				Arguments: block.Input,
			})
		}
	}
	return calls
}

// ---------------------------------------------------------------------------
// StreamEvent
// ---------------------------------------------------------------------------

// StreamEvent is a single event in a streaming response channel.
// The Type field determines which other fields are populated.
//
// Event types:
//   - "response"           — Full response (from message_start)
//   - "content_block_start" — Start of a new content block
//   - "content_block_delta" — Delta update for a content block
//   - "content_block_stop"  — End of a content block
//   - "message_delta"       — Message-level update (usage, stop reason)
//   - "message_stop"        — End of the message stream
//   - "ping"                — Keepalive event
//   - "error"              — Stream error
//   - "done"               — Stream complete (sent after all events, unless
//     context was cancelled)
type StreamEvent struct {
	Type string `json:"type"`

	// ContentBlock carries the full content block (content_block_start).
	ContentBlock *ContentBlock `json:"content_block,omitempty"`

	// Index identifies which content block this event refers to.
	// Uses *int so that index 0 is distinguishable from "not set".
	Index *int `json:"index,omitempty"`

	// Delta carries a partial content block update (content_block_delta).
	Delta *ContentBlock `json:"delta,omitempty"`

	// Response carries the full or partial response (message_start, message_delta).
	Response *Response `json:"response,omitempty"`

	// Error message (error events).
	Error string `json:"error,omitempty"`
}

// ---------------------------------------------------------------------------
// Convenience types
// ---------------------------------------------------------------------------

// ToolCall represents an extracted tool invocation from an LLM response.
type ToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// ToolResult represents the result of a tool execution, ready to be sent
// back to the LLM as a tool result content block.
type ToolResult struct {
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error,omitempty"`
}

// ToContentBlock converts a ToolResult to a ContentBlock for inclusion
// in a Message.
func (tr *ToolResult) ToContentBlock() ContentBlock {
	return ContentBlock{
		Type:               ContentToolResult,
		ToolResultToolUseID: tr.ToolUseID,
		Content:            tr.Content,
		IsError:            tr.IsError,
	}
}

// ---------------------------------------------------------------------------
// Utilities
// ---------------------------------------------------------------------------

// GenerateID creates a unique identifier with the given prefix using
// cryptographic randomness (crypto/rand).
func GenerateID(prefix string) string {
	b := make([]byte, 16)
	// crypto/rand.Read always returns len(b) and nil error on modern systems.
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s_%x", prefix, b)
}
