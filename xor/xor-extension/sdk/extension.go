// Package sdk provides the types and Serve function for building xor extensions.
//
// An extension is a standalone binary that communicates with the xor agent
// over JSONL (JSON Lines) on stdin/stdout. The SDK handles protocol
// serialization and dispatch so extension authors only need to define
// their tools and hooks.
//
// Usage:
//
//	func main() {
//	    ext := &sdk.Extension{
//	        Name:        "my-extension",
//	        Description: "Does useful things",
//	        Tools: []sdk.Tool{
//	            {
//	                Name:        "my-tool",
//	                Description: "Does something useful",
//	                Parameters:  map[string]any{ ... },
//	                Execute:     func(ctx context.Context, args map[string]any) (*sdk.ToolResult, error) {
//	                    return &sdk.ToolResult{Content: "done!"}, nil
//	                },
//	            },
//	        },
//	    }
//	    sdk.Serve(ext)
//	}
package sdk

import "context"

// Extension defines a xor extension. Extensions provide tools and optionally
// listen for hook events.
type Extension struct {
	// Name is the unique identifier for this extension.
	Name string

	// Description is a human-readable description.
	Description string

	// Tools is the list of tools this extension provides.
	Tools []Tool

	// Hooks is the list of lifecycle hooks this extension listens for.
	Hooks []Hook

	// OnInitialize, if set, is called when the agent sends the initialize
	// message. Errors are returned to the agent.
	OnInitialize func(ctx context.Context) error

	// OnShutdown, if set, is called when the agent sends the shutdown
	// message. The extension should clean up resources.
	OnShutdown func(ctx context.Context) error
}

// Tool defines a single tool that the LLM can invoke through this extension.
type Tool struct {
	// Name is the unique tool identifier (e.g., "my-tool").
	Name string

	// Description explains what the tool does to the LLM.
	Description string

	// Parameters is a JSON Schema describing the expected arguments.
	// Example:
	//
	//	map[string]any{
	//	    "type": "object",
	//	    "properties": map[string]any{
	//	        "name": map[string]any{
	//	            "type": "string",
	//	            "description": "The name to greet",
	//	        },
	//	    },
	//	    "required": []any{"name"},
	//	}
	Parameters map[string]any

	// Execute runs the tool with the given arguments. The context can carry
	// deadlines and cancellation. Returns the tool result or an error.
	Execute func(ctx context.Context, args map[string]any) (*ToolResult, error)
}

// ToolResult holds the output of a tool execution.
type ToolResult struct {
	// Content is the text result returned to the agent.
	Content string

	// IsError indicates whether the tool encountered an error.
	// Error results are surfaced differently to the LLM.
	IsError bool
}

// Hook defines a lifecycle hook handler.
type Hook struct {
	// Event is the hook event name (e.g., "before_tool", "session_end").
	Event string

	// Handler is called when the hook event fires.
	Handler func(ctx context.Context, event *Event) error
}

// Event carries data about a hook event.
type Event struct {
	// Type is the event type.
	Type string

	// Data contains event-specific payload.
	Data map[string]any
}

// capabilities builds the capabilities map from the extension's tools and hooks.
func (e *Extension) capabilities() map[string]any {
	toolNames := make([]string, len(e.Tools))
	for i, t := range e.Tools {
		toolNames[i] = t.Name
	}

	hookEvents := make([]string, len(e.Hooks))
	for i, h := range e.Hooks {
		hookEvents[i] = h.Event
	}

	return map[string]any{
		"capabilities": map[string]any{
			"tools": toolNames,
			"hooks": hookEvents,
		},
		"info": map[string]any{
			"name":        e.Name,
			"description": e.Description,
		},
	}
}
