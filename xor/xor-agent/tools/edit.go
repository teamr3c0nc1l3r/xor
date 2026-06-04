package tools

import (
	"context"
	"fmt"
	"os"
	"strings"
)

func EditTool() ToolDefinition {
	return ToolDefinition{
		Name:        "edit",
		Description: "Edit a file by finding and replacing text. Uses exact string matching. Apply multiple edits in one call.",
		Parameters: []byte(`{
			"type": "object",
			"properties": {
				"path": {"type": "string", "description": "File path to edit"},
				"edits": {
					"type": "array",
					"items": {
						"type": "object",
						"properties": {
							"oldText": {"type": "string", "description": "Exact text to find and replace"},
							"newText": {"type": "string", "description": "Replacement text"}
						},
						"required": ["oldText", "newText"]
					}
				}
			},
			"required": ["path", "edits"]
		}`),
		Execute: func(ctx context.Context, args map[string]any) (*ToolResult, error) {
			path, _ := args["path"].(string)
			if path == "" {
				return &ToolResult{Content: "error: path is required", IsError: true}, nil
			}
			editsRaw, ok := args["edits"].([]any)
			if !ok || len(editsRaw) == 0 {
				return &ToolResult{Content: "error: edits array is required", IsError: true}, nil
			}
			content, err := os.ReadFile(path)
			if err != nil {
				return &ToolResult{Content: fmt.Sprintf("error reading file: %v", err), IsError: true}, nil
			}
			text := string(content)
			changes := 0
			for _, e := range editsRaw {
				edit, ok := e.(map[string]any)
				if !ok {
					continue
				}
				oldText, _ := edit["oldText"].(string)
				newText, _ := edit["newText"].(string)
				if oldText == "" {
					continue
				}
				count := strings.Count(text, oldText)
				if count == 0 {
					return &ToolResult{Content: fmt.Sprintf("error: text %q not found in file", oldText), IsError: true}, nil
				}
				text = strings.ReplaceAll(text, oldText, newText)
				changes += count
			}
			if err := os.WriteFile(path, []byte(text), 0644); err != nil {
				return &ToolResult{Content: fmt.Sprintf("error writing file: %v", err), IsError: true}, nil
			}
			return &ToolResult{Content: fmt.Sprintf("applied %d edit(s) to %s", changes, path)}, nil
		},
	}
}
