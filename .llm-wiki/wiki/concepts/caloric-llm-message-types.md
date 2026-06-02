---
type: concept
status: draft
created: 2026-05-29
layer: llm
parent: caloric-llm
---

# caloric-llm: Message Types & Streaming

**Layer:** [[caloric-llm]] (LLM Library)
**Source:** [[pi-feature-spec]] §1, [[pi-feature-spec]] §6

Core data types that flow through every layer of the Caloric stack.

## Content Blocks

```go
type ContentType string
const (
    ContentText       ContentType = "text"
    ContentToolUse    ContentType = "tool_use"
    ContentToolResult ContentType = "tool_result"
    ContentThinking   ContentType = "thinking"
    ContentImage      ContentType = "image"
)

type ContentBlock struct {
    Type       ContentType
    Text       string
    ToolCallID string
    Name       string
    Input      any
    Thinking   string
    Signature  string
    ImageURL   string
    MediaType  string
    Data       []byte
}
```

## Core Messages

```go
type Role string
const (
    RoleUser      Role = "user"
    RoleAssistant Role = "assistant"
    RoleSystem    Role = "system"
    RoleTool      Role = "tool"
)

type Message struct {
    Role    Role
    Content []ContentBlock
}
```

## Request / Response

```go
type Request struct {
    Model       string
    Messages    []Message
    System      string
    Tools       []Tool
    MaxTokens   int
    Temperature float64
    Thinking    *ThinkingConfig
}

type Response struct {
    Content    []ContentBlock
    Usage      Usage
    Thinking   string
    StopReason string
    Model      string
}
```

## Streaming

```go
type StreamEvent struct {
    Type    string       // "text", "tool_use", "thinking", "error", "done"
    Content ContentBlock
    Usage   Usage
    Error   string
}
```

## Tool Format

```go
type Tool struct {
    Name        string
    Description string
    InputSchema any    // JSON Schema
}
```

## Usage Tracking

```go
type Usage struct {
    InputTokens         int
    OutputTokens        int
    CacheReadTokens     int
    CacheCreationTokens int
}
```

All higher layers depend on these types. They must be stable and well-tested.

## References

- [[pi-feature-spec]] §1
- [[caloric-llm-provider-system]]
- [[caloric-agent-loop]]
