package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

// GrepTool returns a ToolDefinition for searching file contents.
// The tool accepts "pattern" (required), "path" (required), and optional "include" glob.
func GrepTool() ToolDefinition {
	return ToolDefinition{
		Name:        "grep",
		Description: "Search file contents for a pattern. Returns matching lines with line numbers. Uses grep -r for recursive directory search.",
		Parameters: json.RawMessage(`{
			"type": "object",
			"properties": {
				"pattern": {
					"type": "string",
					"description": "Search pattern (regex supported, passed to grep -E)"
				},
				"path": {
					"type": "string",
					"description": "File or directory path to search"
				},
				"include": {
					"type": "string",
					"description": "File glob pattern to include (e.g., '*.go', '*.md'). Uses grep --include."
				}
			},
			"required": ["pattern", "path"]
		}`),
		Execute: func(ctx context.Context, args map[string]any) (*ToolResult, error) {
			pattern, _ := args["pattern"].(string)
			path, _ := args["path"].(string)
			include, _ := args["include"].(string)

			if pattern == "" {
				return &ToolResult{
					Content: "Error: missing required argument 'pattern'",
					IsError: true,
				}, nil
			}
			if path == "" {
				return &ToolResult{
					Content: "Error: missing required argument 'path'",
					IsError: true,
				}, nil
			}

			if err := ctx.Err(); err != nil {
				return &ToolResult{
					Content: fmt.Sprintf("Error: operation cancelled: %v", err),
					IsError: true,
				}, nil
			}

			// Build grep arguments.
			cmdArgs := []string{"-n", "-r", "--", pattern, path}
			if strings.TrimSpace(include) != "" {
				cmdArgs = []string{"-n", "-r", "--include", include, "--", pattern, path}
			}

			cmd := exec.CommandContext(ctx, "grep", cmdArgs...)
			output, err := cmd.CombinedOutput()

			content := string(output)
			if err != nil {
				// grep exits with code 1 when no matches are found — not an error.
				if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
					content = "(no matches found)"
				} else {
					content += fmt.Sprintf("\n\n[Search failed: %v]", err)
				}
			}

			truncated, _ := Truncate(content)
			return &ToolResult{Content: truncated}, nil
		},
	}
}
