// Package tools provides tool definitions and a registry for the xor agent.
// ToolDefinition describes a function tool the LLM can invoke, and ToolRegistry
// manages the set of registered tools.
package tools

import (
	"context"
	"encoding/json"
)

// ToolDefinition describes a tool that can be invoked by the LLM agent.
// Each tool has a name, description, JSON Schema parameters, and an Execute function.
type ToolDefinition struct {
	// Name is the unique identifier for this tool (e.g., "read", "bash").
	Name string `json:"name"`

	// Description explains what the tool does to the LLM.
	Description string `json:"description"`

	// Parameters is a JSON Schema describing the expected arguments.
	Parameters json.RawMessage `json:"parameters"`

	// Execute runs the tool with the given arguments and returns a result.
	// The context can carry deadlines and cancellation.
	Execute func(ctx context.Context, args map[string]any) (*ToolResult, error) `json:"-"`

	// OnUpdate is an optional callback for streaming progress updates during
	// tool execution. The agent loop wraps the context with this callback
	// before calling Execute, so tools can retrieve it via GetUpdateCallback.
	// When set, tools that support streaming (e.g., bash) emit intermediate
	// output and progress via this callback.
	OnUpdate func(event ToolUpdateEvent) `json:"-"`
}

// ToolUpdateEvent is emitted during tool execution to provide progress updates
// to the caller (e.g., the TUI or an RPC client).
type ToolUpdateEvent struct {
	// Type identifies the kind of update: "progress", "output", "error", etc.
	Type string `json:"type"`

	// Message is a human-readable update string (e.g., a line of output).
	Message string `json:"message"`

	// Progress is an optional progress indicator from 0.0 to 1.0.
	// A value of 0 means unknown/no progress.
	Progress float64 `json:"progress"`
}

// ToolResult holds the output of a tool execution.
type ToolResult struct {
	// Content is the text output from the tool.
	Content string `json:"content"`

	// IsError indicates whether the tool encountered an error.
	IsError bool `json:"is_error"`
}

// ---------------------------------------------------------------------------
// Context helpers for tool update callbacks
// ---------------------------------------------------------------------------

type updateCallbackKey struct{}

// WithUpdateCallback stores an update callback in the context so that tools
// can stream progress updates during execution. The agent loop calls this
// before invoking a tool's Execute function when the tool has an OnUpdate set.
func WithUpdateCallback(ctx context.Context, fn func(ToolUpdateEvent)) context.Context {
	return context.WithValue(ctx, updateCallbackKey{}, fn)
}

// GetUpdateCallback retrieves the update callback from the context.
// Returns nil if no callback is set. Tools that support streaming (e.g., bash)
// should call this and invoke the returned function for each line of output.
func GetUpdateCallback(ctx context.Context) func(ToolUpdateEvent) {
	fn, _ := ctx.Value(updateCallbackKey{}).(func(ToolUpdateEvent))
	return fn
}
