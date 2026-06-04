---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# Snowball Phase 5: Capn Proto Extensions + Go Agent SDK

**Layer:** [[xor-agent]] (Agent Framework)
**Methodology:** Snowball — this phase ends with a testable deliverable.

## Goal

Extension manager with subprocess lifecycle, Capn Proto RPC over pipes, Go SDK (xor-extension module) for writing tool/hook extensions, **and a Go Agent SDK (xor-sdk/go) for building XOR-powered applications programmatically** — create agents, register tools, send prompts, stream responses. Also: fsnotify hot reload, 3-tier discovery, ship embedding.

## Testable Deliverable

1. **Extension SDK path:** Write a simple tool extension in Go (using xor-extension/sdk), compile, load via profile, call it from agent. Extension hot-reloads on source change.
2. **Agent SDK path:** Write a Go program that imports `xor-sdk/go`, creates an agent with custom tools, sends a prompt via `agent.Prompt()`, and streams the response.

## Dependencies

Previous snowball phases must be complete before this phase starts.

## Packages

```
xor-agent/extension/: types.go, manager.go, client.go (capnp rpc.Conn), protocol.capnp, discovery.go (3-tier), build.go, ship.go, goroutines.go, watcher.go
xor-extension/sdk/: serve.go, extension.go, context.go, protocol.go, result.go (extension SDK for writing tools/hooks as subprocess extensions)
xor-sdk/go/: agent.go (NewAgent, Prompt, RegisterTool), session.go, tool.go, hook.go, stream.go, option.go (agent SDK for building XOR-powered applications in Go)
```

Separate go.mod for xor-extension and xor-sdk/go.

## Key Interfaces & Types

```go
ExtensionManager { StartAll(ctx), Shutdown(), Reload(name), Get(name) -> ManagedExtension }. ManagedExtension { Name, Type, Capabilities, Cmd, Client }. ExtensionServer { Serve(ext *Extension) }

// Agent SDK
AgentSDK { NewAgent(config) -> *Agent, Agent.Prompt(ctx, msg) -> *Stream, Agent.RegisterTool(tool), Agent.OnHook(event, handler), Agent.Session() -> *Session, Agent.Close() }
Stream { Next() -> ResponseEvent, Close(), Events() <- chan ResponseEvent }
ToolDefinition { Name, Description, Parameters, Execute }
```

## Test Plan

1. **Extension SDK:** Write a "hello-extension" that registers a "hello" tool. Build, load, call from agent. Verify output. Modify source, verify hot-reload picks it up.
2. **Agent SDK:** Write a Go program that imports xor-sdk/go, creates an agent with a custom calculator tool, sends a prompt via `agent.Prompt()`, and streams token-by-token responses. Also: load the same tool extension from phase 1 via profile and call it from the SDK-created agent.

## References

- [[xor-agent-loop]]
- [[xor-tool-system]]
- [[xor-session-management]]
- [[*xor-* specs from concept pages]]

## Go Agent SDK

The Go Agent SDK (`xor-sdk/go`) provides a programmatic interface for building XOR-powered applications in Go. Unlike the extension SDK (`xor-extension/sdk`) which is for writing subprocess tool/hook extensions, the agent SDK creates full Agent instances in-process.

### Core Surface

| Function/Method | Description |
|------------------|-------------|
| `NewAgent(config ...Option)` | Creates a new Agent instance with optional configuration. Provider, model, tool registry, and hooks are configured via functional options. |
| `agent.Prompt(ctx, msg)` | Sends a user message/prompt to the agent. Returns a `*Stream` for consuming the response incrementally. |
| `agent.RegisterTool(tool)` | Registers a `ToolDefinition` with the agent. Tools are available for the LLM to invoke during prompt processing. |
| `agent.OnHook(event, handler)` | Registers lifecycle hooks (session start/end, tool call, error). Handlers receive typed event payloads. |
| `agent.Session()` | Returns the current `*Session` — conversation history, metadata, and state management. |
| `agent.Close()` | Gracefully shuts down the agent: flushes pending work, closes the session, releases resources. |

### Stream & ToolDefinition Types

```go
type Stream struct {
    // Next blocks until the next response event arrives or the stream is closed.
    // Returns io.EOF when the response is complete.
    Next() (ResponseEvent, error)
    // Events returns a read-only channel for event-driven consumption.
    Events() <-chan ResponseEvent
    // Close terminates the stream early.
    Close() error
}

type ToolDefinition struct {
    Name        string
    Description string
    Parameters  map[string]any  // JSON Schema for tool parameters
    Execute     func(ctx context.Context, args map[string]any) (any, error)
}
```

### Usage Pattern

```go
import xoragent "xor-sdk/go"

func main() {
    agent := xoragent.NewAgent(
        xoragent.WithModel("claude-sonnet-4"),
        xoragent.WithSystemPrompt("You are a helpful assistant."),
    )
    defer agent.Close()

    agent.RegisterTool(xoragent.ToolDefinition{
        Name:        "calculator",
        Description: "Evaluate a mathematical expression",
        Parameters:  map[string]any{"type": "object", /* ... */},
        Execute:     func(ctx context.Context, args map[string]any) (any, error) {
            expr := args["expression"].(string)
            return eval(expr), nil
        },
    })

    stream := agent.Prompt(context.Background(), "What is 2 + 2?")
    defer stream.Close()

    for {
        event, err := stream.Next()
        if err == io.EOF {
            break
        }
        // handle event (text delta, tool call, etc.)
    }
}
```

### Relationship to Extension SDK

| Aspect | xor-extension/sdk | xor-sdk/go |
|--------|-------------------|------------|
| Purpose | Write subprocess tool/hook extensions | Build XOR-powered Go applications |
| Runtime | Separate binary, Capn Proto RPC over pipe | In-process Agent instance |
| Deployment | Loaded by xor-agent via profile | Imported as Go module |
| Lifecycle | Managed by ExtensionManager | Managed by caller (NewAgent/Close) |
| Tools | Registered via ExtensionServer | Registered via RegisterTool |
