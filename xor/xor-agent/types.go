// Package xoragent implements the core agent loop for xor.
// It manages conversation state, calls the LLM provider, executes tools,
// and loops until a final response is produced.
//
// Phase 1: Prompt() is NOT safe for concurrent use. The mutex protects
// State() and Messages() accessors for single-goroutine observation.
// Full thread-safety is a Phase 2 goal.
package xoragent

import (
	xorllm "github.com/earendil-works/xor/xor-llm"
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

	// Tools is the list of tools available to the agent.
	Tools []tools.ToolDefinition

	// SystemPrompt overrides the default system prompt.
	// If empty, a default coding assistant prompt is used.
	SystemPrompt string

	// Verbose enables detailed logging of agent operations.
	Verbose bool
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
