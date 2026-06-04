---
type: concept
status: draft
created: 2026-05-29
layer: agent
parent: xor-agent
---

# xor-agent: Tool System

**Layer:** [[xor-agent]] (Agent Framework)
**Source:** [[pi-feature-spec]] §7 — Built-in Tools

The tool system provides the LLM with actions it can take (read files, write code, run commands, etc.).

## Tool Interface

```go
type Tool struct {
    Name        string
    Description string
    Parameters  map[string]any    // JSON Schema
    Execute     func(ctx context.Context, params map[string]any) (*ToolResult, error)
}

type ToolResult struct {
    Content []ContentBlock
    Details map[string]any
    IsError bool
}
```

## Built-in Tools

| Tool | Description | Parameters | Priority |
|------|-------------|------------|----------|
| read | Read file contents | path, offset?, limit? | Must-have |
| write | Write file | path, content | Must-have |
| edit | Edit via text replacement | path, edits[{oldText, newText}] | Must-have |
| bash | Execute shell command | command, timeout? | Must-have |
| grep | Search file contents | pattern, path?, include?, exclude? | Must-have |
| find | Find files by pattern | pattern, path? | Must-have |
| ls | List directory | path? | Should-have |

## Tool Execution

```go
func (a *Agent) ExecuteTool(ctx context.Context, call ToolCall) *ToolResult {
    tool, ok := a.tools[call.Name]
    if !ok { return errorResult("unknown tool") }

    // Run hooks
    for _, hook := range a.hooks.BeforeToolCall {
        hook(ctx, call)
    }

    result := tool.Execute(ctx, call.Args)

    // Run hooks
    for _, hook := range a.hooks.AfterToolCall {
        hook(ctx, call, result)
    }

    return result
}
```

## Output Truncation

All tool output must be truncated to avoid flooding the LLM context:

| Limit | Value |
|-------|-------|
| Max bytes | 50 KB |
| Max lines | 2000 |

Truncated output signals where to find the full content (temp file path).

## Tool Concurrency Safety

Use a per-file mutation queue so concurrent tool calls don't overwrite each other:

```go
// Tools that mutate the same file share a queue
Edit(path) → wait → read → apply → write → release
Write(path) → wait → write → release
```

## Tool Override

Config can override built-in tools with custom implementations (see [[xor-configuration]]).

## References

- [[pi-feature-spec]] §7
- [[xor-agent-loop]]
- [[xor-extension-system]]  
- [[xor-plugin-sandbox-provider]]
- [[xor-sandbox-integration]]
