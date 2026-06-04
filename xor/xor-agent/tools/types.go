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
}

// ToolResult holds the output of a tool execution.
type ToolResult struct {
	// Content is the text output from the tool.
	Content string `json:"content"`

	// IsError indicates whether the tool encountered an error.
	IsError bool `json:"is_error"`
}
