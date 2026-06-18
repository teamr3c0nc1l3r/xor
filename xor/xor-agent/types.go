// Package xoragent implements the core agent loop for xor.
// It manages conversation state, calls the LLM provider, executes tools,
// and loops until a final response is produced.
//
// Phase 1: Prompt() is NOT safe for concurrent use. The mutex protects
// State() and Messages() accessors for single-goroutine observation.
// Full thread-safety is a Phase 2 goal.
package xoragent

import (
	"context"

	xorllm "github.com/earendil-works/xor/xor-llm"
	agentcontext "github.com/earendil-works/xor/xor-agent/context"
	"github.com/earendil-works/xor/xor-agent/prompts"
	"github.com/earendil-works/xor/xor-agent/skills"
	"github.com/earendil-works/xor/xor-agent/tools"
)

// AgentConfig holds configuration for creating an Agent.
type AgentConfig struct {
	// Provider is the LLM provider to use for completions.
	Provider xorllm.Provider

	// Model is the model identifier (e.g., "deepseek-v4-flash").
	Model string

	// MaxTokens is the maximum number of tokens to generate per LLM call.
	// 0 means use the provider's default.
	MaxTokens int

	// Thinking selects the extended-thinking depth. Empty or
	// ThinkingNone disables thinking; "low" / "medium" / "high"
	// request progressively deeper reasoning. The provider may or
	// may not honor the request.
	Thinking xorllm.ThinkingLevel

	// Tools is the list of tools available to the agent.
	Tools []tools.ToolDefinition

	// SystemPrompt overrides the default system prompt.
	// If empty, a default coding assistant prompt is used.
	SystemPrompt string

	// Verbose enables detailed logging of agent operations.
	Verbose bool

	// OnEvent is an optional callback for agent events. When set, the agent
	// calls it for each significant event during Prompt execution (text,
	// tool_use, tool_result, thinking, error, done, usage). If the callback
	// returns an error, the agent loop is aborted.
	OnEvent func(ctx context.Context, event AgentEvent) error

	// Optional loaders. When set, their discovered content is
	// injected into the system prompt at buildSystemPrompt time.
	//
	//   - Skills  — discovered skill descriptions are appended.
	//   - Context — AGENTS.md / CLAUDE.md / SYSTEM.md / APPEND_SYSTEM.md
	//               content is included (info / append / replace semantics).
	//   - Prompts — discovered prompt templates (exposed via the agent
	//               accessors; not auto-injected into the system prompt).
	//
	// ExtensionManager is loaded separately by the CLI; the Agent does
	// not own the ExtensionManager lifecycle in this version.
	Skills  *skills.SkillLoader
	Context *agentcontext.ContextFileLoader
	Prompts *prompts.PromptLoader
}

// AgentState represents the current state of the agent.
type AgentState int

const (
	// StateIdle means the agent is ready for input.
	StateIdle AgentState = iota
	// StateThinking means the agent is waiting for an LLM response.
	StateThinking
	// StateExecuting means the agent is executing tool calls.
	StateExecuting
	// StateError means the agent encountered an unrecoverable error.
	StateError
)

// ---------------------------------------------------------------------------
// AgentEvent
// ---------------------------------------------------------------------------

// AgentEventType identifies the kind of event emitted by the agent during
// Prompt execution.
type AgentEventType string

const (
	AgentText       AgentEventType = "text"
	AgentToolUse    AgentEventType = "tool_use"
	AgentToolResult AgentEventType = "tool_result"
	AgentThinking   AgentEventType = "thinking"
	AgentError      AgentEventType = "error"
	AgentDone       AgentEventType = "done"
	AgentUsage      AgentEventType = "usage"
)

// AgentEvent represents an event emitted during agent execution.
// The Type field determines which other fields are populated.
type AgentEvent struct {
	// Type identifies the kind of event.
	Type AgentEventType

	// Content carries text content for text, tool_result, error, and thinking events.
	Content string

	// Data carries additional structured data per event type:
	//
	//	AgentToolUse:    {"name":"tool_name","input":"{\"path\":\"...\"}","id":"toolu_xxx"}
	//	AgentToolResult: {"id":"toolu_xxx","is_error":false}
	//	AgentDone:       {"stop_reason":"end_turn"}
	//	AgentUsage:      {"input_tokens":100,"output_tokens":50,"thinking_tokens":10}
	Data map[string]any
}

// String returns a human-readable name for the agent state.
func (s AgentState) String() string {
	switch s {
	case StateIdle:
		return "idle"
	case StateThinking:
		return "thinking"
	case StateExecuting:
		return "executing"
	case StateError:
		return "error"
	default:
		return "unknown"
	}
}
