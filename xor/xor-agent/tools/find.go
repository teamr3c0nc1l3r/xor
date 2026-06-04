package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func FindTool() ToolDefinition {
	return ToolDefinition{
		Name:        "find",
		Description: "Find files matching a pattern in a directory. Supports glob patterns like *.go, **/*.md, etc.",
		Parameters: []byte(`{
			"type": "object",
			"properties": {
				"pattern": {"type": "string", "description": "Glob pattern to search for (e.g., *.go, **/*.md, main*) "},
				"path": {"type": "string", "description": "Directory to search in (default: current directory)"}
			},
			"required": ["pattern"]
		}`),
		Execute: func(ctx context.Context, args map[string]any) (*ToolResult, error) {
			pattern, _ := args["pattern"].(string)
			searchPath, _ := args["path"].(string)
			if pattern == "" {
				return &ToolResult{Content: "error: pattern is required", IsError: true}, nil
			}
			if searchPath == "" {
				searchPath = "."
			}
			abs, err := filepath.Abs(searchPath)
			if err != nil {
				return &ToolResult{Content: fmt.Sprintf("error: %v", err), IsError: true}, nil
			}
			matches, err := filepath.Glob(filepath.Join(abs, pattern))
			if err != nil {
				return &ToolResult{Content: fmt.Sprintf("error: %v", err), IsError: true}, nil
			}
			// If simple glob returns nothing, try recursive
			if len(matches) == 0 && strings.Contains(pattern, "**") {
				matches = []string{}
				filepath.Walk(abs, func(p string, fi os.FileInfo, err error) error {
					if err != nil {
						return nil
					}
					matched, _ := filepath.Match(pattern, filepath.Base(p))
					if matched {
						matches = append(matches, p)
					}
					return nil
				})
			}
			if len(matches) == 0 {
				return &ToolResult{Content: fmt.Sprintf("no files matching %q in %s", pattern, abs)}, nil
			}
			var b strings.Builder
			for _, m := range matches {
				rel, _ := filepath.Rel(abs, m)
				if rel == "." {
					continue
				}
				b.WriteString(rel)
				b.WriteString("\n")
			}
			result := strings.TrimRight(b.String(), "\n")
			truncated := false
			if len(result) > 5000 {
				result = result[:5000] + "\n... (truncated)"
				truncated = true
			}
			if truncated {
				result += fmt.Sprintf("\n%d file(s) matched", len(matches))
			}
			return &ToolResult{Content: result}, nil
		},
	}
}
