package tools

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// BashTool returns a ToolDefinition for executing shell commands.
// The tool accepts "command" (required), optional "description", and optional "timeout" (seconds).
//
// When an update callback is attached via the context (see WithUpdateCallback),
// the tool streams output lines as they are produced, enabling real-time display
// in the TUI or other progress-aware consumers.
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

			// Check if a streaming callback is available.
			updateFn := GetUpdateCallback(ctx)

			if updateFn != nil {
				// --- Streaming mode ---
				// Capture both stdout and stderr while streaming lines
				// through the update callback as they are produced.
				stdout, err := cmd.StdoutPipe()
				if err != nil {
					return &ToolResult{
						Content: fmt.Sprintf("Error creating stdout pipe: %v", err),
						IsError: true,
					}, nil
				}
				stderr, err := cmd.StderrPipe()
				if err != nil {
					return &ToolResult{
						Content: fmt.Sprintf("Error creating stderr pipe: %v", err),
						IsError: true,
					}, nil
				}

				if err := cmd.Start(); err != nil {
					return &ToolResult{
						Content: fmt.Sprintf("Error starting command: %v", err),
						IsError: true,
					}, nil
				}

				var output strings.Builder
				var wg sync.WaitGroup

				// Read stdout line by line.
				wg.Add(1)
				go func() {
					defer wg.Done()
					scanner := bufio.NewScanner(stdout)
					// Increase scanner buffer for long lines (default 64KB).
					scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024)
					for scanner.Scan() {
						line := scanner.Text()
						output.WriteString(line)
						output.WriteString("\n")
						updateFn(ToolUpdateEvent{
							Type:    "output",
							Message: line,
						})
					}
				}()

				// Read stderr line by line (merged into output).
				wg.Add(1)
				go func() {
					defer wg.Done()
					scanner := bufio.NewScanner(stderr)
					scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024)
					for scanner.Scan() {
						line := scanner.Text()
						output.WriteString(line)
						output.WriteString("\n")
						updateFn(ToolUpdateEvent{
							Type:    "output",
							Message: line,
						})
					}
				}()

				wg.Wait()
				err = cmd.Wait()

				content := output.String()
				if err != nil {
					if cmdCtx.Err() == context.DeadlineExceeded {
						content += fmt.Sprintf("\n\n[Command timed out after %v]", timeout)
					} else {
						content += fmt.Sprintf("\n\n[Command failed: %v]", err)
					}
					updateFn(ToolUpdateEvent{
						Type:    "error",
						Message: fmt.Sprintf("Command failed: %v", err),
					})
				}

				updateFn(ToolUpdateEvent{
					Type:     "done",
					Message:  "command completed",
					Progress: 1.0,
				})

				truncated, _ := Truncate(content)
				return &ToolResult{Content: truncated}, nil
			}

			// --- Non-streaming mode (original path) ---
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
