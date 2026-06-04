package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

func WriteTool() ToolDefinition {
	return ToolDefinition{
		Name:        "write",
		Description: "Write content to a file. Creates the file if it doesn't exist. Creates parent directories as needed.",
		Parameters: []byte(`{
			"type": "object",
			"properties": {
				"path": {"type": "string", "description": "File path to write to"},
				"content": {"type": "string", "description": "Content to write"}
			},
			"required": ["path", "content"]
		}`),
		Execute: func(ctx context.Context, args map[string]any) (*ToolResult, error) {
			path, _ := args["path"].(string)
			content, _ := args["content"].(string)
			if path == "" {
				return &ToolResult{Content: "error: path is required", IsError: true}, nil
			}
			abs, err := filepath.Abs(path)
			if err != nil {
				return &ToolResult{Content: fmt.Sprintf("error: %v", err), IsError: true}, nil
			}
			if err := os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
				return &ToolResult{Content: fmt.Sprintf("error creating directories: %v", err), IsError: true}, nil
			}
			if err := os.WriteFile(abs, []byte(content), 0644); err != nil {
				return &ToolResult{Content: fmt.Sprintf("error writing file: %v", err), IsError: true}, nil
			}
			return &ToolResult{Content: fmt.Sprintf("wrote %d bytes to %s", len(content), abs)}, nil
		},
	}
}
