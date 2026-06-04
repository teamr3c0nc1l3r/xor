package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
)

// ReadTool returns a ToolDefinition for reading file contents.
// The tool accepts a "path" argument pointing to the file to read.
// Content is truncated per Truncate limits (50KB / 2000 lines).
func ReadTool() ToolDefinition {
	return ToolDefinition{
		Name:        "read",
		Description: "Read the contents of a file. Returns the file content as text, truncated at 2000 lines or 50KB.",
		Parameters: json.RawMessage(`{
			"type": "object",
			"properties": {
				"path": {
					"type": "string",
					"description": "Path to the file to read (absolute or relative to current directory)"
				}
			},
			"required": ["path"]
		}`),
		Execute: func(ctx context.Context, args map[string]any) (*ToolResult, error) {
			path, ok := args["path"].(string)
			if !ok || path == "" {
				return &ToolResult{
					Content: "Error: missing or invalid 'path' argument (must be a non-empty string)",
					IsError: true,
				}, nil
			}

			// Check context hasn't been cancelled.
			if err := ctx.Err(); err != nil {
				return &ToolResult{
					Content: fmt.Sprintf("Error: operation cancelled: %v", err),
					IsError: true,
				}, nil
			}

			data, err := os.ReadFile(path)
			if err != nil {
				return &ToolResult{
					Content: fmt.Sprintf("Error reading file %q: %v", path, err),
					IsError: true,
				}, nil
			}

			content := string(data)
			truncated, _ := Truncate(content)
			return &ToolResult{Content: truncated}, nil
		},
	}
}
