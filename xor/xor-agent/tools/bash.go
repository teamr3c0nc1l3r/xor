package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"time"
)

// BashTool returns a ToolDefinition for executing shell commands.
// The tool accepts "command" (required), optional "description", and optional "timeout" (seconds).
func BashTool() ToolDefinition {
	return ToolDefinition{
		Name:        "bash",
		Description: "Execute a shell command. Returns stdout and stderr combined. Use for running tools, scripts, or inspecting the system.",
		Parameters: json.RawMessage(`{
			"type": "object",
			"properties": {
				"command": {
					"type": "string",
					"description": "Shell command to execute"
				},
				"description": {
					"type": "string",
					"description": "Brief description of what the command does (for logging)"
				},
				"timeout": {
					"type": "number",
					"description": "Timeout in seconds (default: 30, max: 300)"
				}
			},
			"required": ["command"]
		}`),
		Execute: func(ctx context.Context, args map[string]any) (*ToolResult, error) {
			command, ok := args["command"].(string)
			if !ok || command == "" {
				return &ToolResult{
					Content: "Error: missing or invalid 'command' argument (must be a non-empty string)",
					IsError: true,
				}, nil
			}

			// Determine timeout: default 30s, max 300s.
			timeout := 30 * time.Second
			if timeoutVal, ok := args["timeout"]; ok {
				if t, ok := timeoutVal.(float64); ok && t > 0 {
					d := time.Duration(t) * time.Second
					if d > 300*time.Second {
						d = 300 * time.Second
					}
					timeout = d
				}
			}

			// Create a context with the configured timeout.
			cmdCtx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()

			cmd := exec.CommandContext(cmdCtx, "bash", "-c", command)
			output, err := cmd.CombinedOutput()

			content := string(output)
			if err != nil {
				if cmdCtx.Err() == context.DeadlineExceeded {
					content += fmt.Sprintf("\n\n[Command timed out after %v]", timeout)
				} else {
					content += fmt.Sprintf("\n\n[Command failed: %v]", err)
				}
			}

			truncated, _ := Truncate(content)
			return &ToolResult{Content: truncated}, nil
		},
	}
}
