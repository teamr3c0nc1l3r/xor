package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func LsTool() ToolDefinition {
	return ToolDefinition{
		Name:        "ls",
		Description: "List directory contents with file sizes and types.",
		Parameters: []byte(`{
			"type": "object",
			"properties": {
				"path": {"type": "string", "description": "Directory to list (default: current directory)"}
			}
		}`),
		Execute: func(ctx context.Context, args map[string]any) (*ToolResult, error) {
			dir, _ := args["path"].(string)
			if dir == "" {
				dir = "."
			}
			abs, err := filepath.Abs(dir)
			if err != nil {
				return &ToolResult{Content: fmt.Sprintf("error: %v", err), IsError: true}, nil
			}
			entries, err := os.ReadDir(abs)
			if err != nil {
				return &ToolResult{Content: fmt.Sprintf("error: %v", err), IsError: true}, nil
			}
			sort.Slice(entries, func(i, j int) bool {
				if entries[i].IsDir() != entries[j].IsDir() {
					return entries[i].IsDir()
				}
				return strings.ToLower(entries[i].Name()) < strings.ToLower(entries[j].Name())
			})
			var b strings.Builder
			b.WriteString(fmt.Sprintf("total %d entries in %s\n", len(entries), abs))
			for _, e := range entries {
				info, err := e.Info()
				size := ""
				marker := " "
				if err == nil {
					if e.IsDir() {
						size = fmt.Sprintf("%4d", info.Size())
						marker = "d"
					} else {
						size = fmt.Sprintf("%4d", info.Size())
						marker = "-"
					}
				}
				b.WriteString(fmt.Sprintf("%s %s %s\n", marker, size, e.Name()))
			}
			return &ToolResult{Content: strings.TrimRight(b.String(), "\n")}, nil
		},
	}
}
