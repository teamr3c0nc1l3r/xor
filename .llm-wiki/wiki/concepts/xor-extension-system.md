---
type: concept
status: draft
created: 2026-06-02
layer: agent
parent: xor-agent
---

# xor-agent: Extension System

**Layer:** [[xor-agent]] (Agent Framework)
**Source:** LLM Week brainstorm 2026-06-02

The extension system allows users to extend Xor with custom tools, hooks, and commands — all written in **Go**. Extensions are compiled Go programs that communicate with the Xor agent via a subprocess protocol.

## Core Principle

> **Everything is Go.** Extensions are not scripts in a dynamic language. They are real Go programs compiled to native binaries (development mode) or embedded into the main binary (ship mode). This gives full access to Go's ecosystem, performance, and type safety.

## Extension Protocol

Extensions communicate with the Xor agent via **JSONL over stdin/stdout** — the same wire format as MCP (Model Context Protocol). This keeps the interface language-agnostic in theory but Go-first in practice.

```mermaid
sequenceDiagram
    participant Agent as Xor Agent (main process)
    participant Ext as Extension Proc (Go binary)
    Note over Agent,Ext: JSONL stdin/stdout protocol
    Agent->>Ext: initialize request
    Ext-->>Agent: capabilities response
    Agent->>Ext: tools/call request
    Ext-->>Agent: tool result response
    Agent->>Ext: shutdown
```

### Extension Lifecycle

1. **Load** — Agent starts the extension subprocess on session startup (or lazily on first use)
2. **Handshake** — Agent sends `initialize`, extension responds with capabilities
3. **Execute** — Agent sends tool/hook invocations, extension responds with results
4. **Shutdown** — Agent sends `shutdown` and terminates the subprocess
5. **Reload** — Agent kills subprocess, recompiles (if source changed), restarts

### Protocol Messages

```json
// Agent → Extension: Initialize
{"id":"init-1","method":"initialize","params":{"protocolVersion":"2026-06-02"}}

// Extension → Agent: Capabilities
{"id":"init-1","result":{"capabilities":{"tools":["code-review","vuln-scan"],"hooks":["before_tool","after_tool"]}}}

// Agent → Extension: Execute tool
{"id":"exec-1","method":"tools/call","params":{"name":"code-review","arguments":{"path":"./main.go"}}}

// Extension → Agent: Tool result
{"id":"exec-1","result":{"content":[{"type":"text","text":"3 issues found..."}],"isError":false}}

// Agent → Extension: Shutdown
{"id":"shutdown-1","method":"shutdown"}
```

## Extension SDK

Extensions use the Xor Extension SDK, a Go library that handles the protocol:

```go
// xor/extension/sdk.go
package extension

import (
    "xor/extension/api"
)

func main() {
    api.Serve(&api.Extension{
        Name: "code-review",
        Tools: []api.Tool{
            {
                Name:        "code-review",
                Description: "Run Go static analysis on files",
                Schema: map[string]any{
                    "type": "object",
                    "properties": map[string]any{
                        "path": map[string]any{"type": "string"},
                    },
                    "required": []string{"path"},
                },
                Execute: func(ctx *api.Context, params map[string]any) (*api.Result, error) {
                    out, err := ctx.Exec("go vet " + params["path"].(string))
                    if err != nil {
                        return api.ErrorResult(err), nil
                    }
                    return api.TextResult(out), nil
                },
            },
        },
        Hooks: []api.Hook{
            {
                Event: "before_tool",
                Handler: func(ctx *api.Context, event *api.Event) error {
                    ctx.Log("tool %s about to run", event.ToolCall.Name)
                    return nil
                },
            },
        },
    })
}
```

The SDK handles:
- JSONL protocol parsing and serialization
- Context injection (`ctx.Exec`, `ctx.ReadFile`, `ctx.Fetch`, `ctx.Log`)
- Graceful shutdown on parent process exit
- Structured error reporting

## Context API (what extensions can do)

```go
type Context struct {
    // Execute a shell command (respects sandbox settings)
    Exec(command string, opts ...ExecOption) (string, error)
    
    // Read a file (respects truncation limits)
    ReadFile(path string) (string, error)
    
    // Write a file
    WriteFile(path string, content string) error
    
    // Make HTTP request (subject to profile network policy)
    Fetch(url string, opts ...FetchOption) (*http.Response, error)
    
    // Read environment variable
    Getenv(key string) string
    
    // Log for debugging (goes to agent's verbose log)
    Log(format string, args ...any)
    
    // Report progress for long-running operations
    Progress(percent int, message string)
}
```

## Extension Development Workflow

### Development Mode

Extensions live in `~/.xor/extensions/<name>/` as a standard Go module:

```
~/.xor/extensions/
├── code-review/
│   ├── go.mod
│   ├── go.sum
│   └── main.go
└── vuln-scan/
    ├── go.mod
    └── main.go
```

Xor manages the compilation and lifecycle:

1. User writes Go code in the extension directory
2. Xor detects the extension via the profile
3. On first use (or on source change), Xor runs `go build -o <cache>/extensions/<name> ./...` in the extension directory
4. Xor starts the compiled binary as a subprocess
5. On source file change, Xor recompiles and restarts the subprocess (hot reload)
6. Compilation errors are reported in the agent UI

### Extension Config

Extensions can receive configuration from the profile:

```yaml
# In the profile
extensions:
  code-review:
    autoReload: true
    config:
      severity: warning
      exclude: ["vendor/"]
```

The config is passed during the `initialize` handshake and is available in the extension via the Context:

```go
config := ctx.Config() // map[string]any from profile
```

## Extension Types

| Type | Description | Interface |
|------|-------------|-----------|
| **Tool extensions** | Register custom tools for the LLM to call | `tools.Tool` |
| **Hook extensions** | Listen to agent lifecycle events | `hooks.Hook` |
| **Command extensions** | Register `/command` slash commands | `commands.Command` |
| **Render extensions** | Custom TUI message rendering | `render.Renderer` |

## Plugin Package Alternative

For users who want to avoid the subprocess overhead, extensions can also be compiled as **Go plugins** (`.so` files) using Go's `plugin` package for Linux:

```go
// Load plugin
p, err := plugin.Open("code-review.so")
exec, err := p.Lookup("ExecuteExtension")
```

**Limitations (why subprocess is the default):**
- Go plugins cannot be unloaded (memory accumulates on hot reload)
- Plugin and host must use identical Go version and module dependencies
- Linux-only in practice
- Subprocess approach works identically on all platforms

**When to use plugins:**
- Performance-sensitive extensions (frequent calls with small payloads)
- Local-only development where the plugin constraints are acceptable

## Hot Reload

Xor's extension manager watches extension source files for changes:

```go
type ExtensionManager struct {
    extensions map[string]*ManagedExtension
    watcher    *fsnotify.Watcher
}

type ManagedExtension struct {
    Name    string
    Source  string   // path to extension directory
    Binary  string   // path to compiled binary
    Cmd     *exec.Cmd
    Client  *jsonl.Client
}
```

On file change:
1. Gracefully shut down the running subprocess (SIGTERM)
2. Recompile the extension binary
3. If compilation succeeds: start the new binary, re-initialize
4. If compilation fails: report error, keep old binary running

The compile step is fast because Go compiles individual packages quickly.

## References

- [[xor-profiles]]
- [[xor-ship-system]]
- [[xor-tool-system]]
- [[xor-agent-loop]]
