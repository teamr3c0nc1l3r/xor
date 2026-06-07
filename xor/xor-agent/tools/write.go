package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// WriteTool returns a ToolDefinition for writing content to a file.
// File writes are serialized per-path via DefaultMutationQueue to prevent
// concurrent modifications to the same file.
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

			var result string
			err = DefaultMutationQueue.WithFileLock(abs, func() error {
				if err := os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
					return fmt.Errorf("error creating directories: %w", err)
				}
				if err := os.WriteFile(abs, []byte(content), 0644); err != nil {
					return fmt.Errorf("error writing file: %w", err)
				}
				result = fmt.Sprintf("wrote %d bytes to %s", len(content), abs)
				return nil
			})
			if err != nil {
				return &ToolResult{Content: fmt.Sprintf("error: %v", err), IsError: true}, nil
			}
			return &ToolResult{Content: result}, nil
		},
	}
}
