---
type: concept
status: draft
created: 2026-05-29
layer: agent
parent: caloric-agent
---

# caloric-agent: Agent Loop

**Layer:** [[caloric-agent]] (Agent Framework)
**Source:** [[pi-feature-spec]] §1 — Agent Loop

The core runtime: receive user input → call LLM → execute tool calls → return results → repeat.

## Loop Flow

```
User Input → Build Messages → Call LLM → Parse Response
                                           │
                              ┌────────────┤
                              │            │
                         Has Tools     No Tools
                              │            │
                         Execute All       │
                              │            │
                         Add Results       │
                              │            │
                         └──── Loop ──────┘
                                           │
                                        Done
```

## Agent State

```go
type AgentState string
const (
    StateIdle       AgentState = "idle"
    StateThinking   AgentState = "thinking"
    stateExecuting  AgentState = "executing"
    StateWaiting    AgentState = "waiting"     // waiting for user input (steering)
    stateCompacting AgentState = "compacting"
    stateError      AgentState = "error"
)

type Agent struct {
    provider    caloricllm.Provider
    model       caloricllm.Model
    messages    []caloricllm.Message
    tools       map[string]Tool
    session     *Session
    state       AgentState
    thinkingLvl caloricllm.ThinkingLevel
}
```

## System Prompt

```go
type SystemPrompt struct {
    Default     string         // Built-in agent prompt
    Append      string         // From APPEND_SYSTEM.md
    Override    string         // From SYSTEM.md
    Skills      []Skill        // Active skill descriptions
    Tools       []Tool         // Tool definitions (JSON)
    ContextFiles []string      // AGENTS.md content
}
```

Build order:
1. Default system prompt
2. Append context files (AGENTS.md)
3. Append active skill descriptions
4. Inject tool definitions
5. Append SYSTEM.md override (if set)
6. Append APPEND_SYSTEM.md content

## Turn Tracking

Each user message starts a "turn". A turn includes:
- 1+ assistant responses
- All tool calls and results
- Ends at next user message (or session end)

## Config

```yaml
agent:
  maxTokens: 16384
  temperature: 0
  systemPrompt: ""          # override default
  appendSystemPrompt: ""    # append to default
```

## References

- [[pi-feature-spec]] §1
- [[caloric-tool-system]]
- [[caloric-session-management]]
- [[caloric-llm-message-types]]
