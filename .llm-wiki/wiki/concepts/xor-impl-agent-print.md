---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# Snowball Phase 1: Minimal Agent + Print Mode

**Layer:** [[xor-agent]] (Agent Framework)
**Methodology:** Snowball — this phase ends with a testable deliverable.

## Goal

Agent loop with mock provider, single read tool, print mode CLI that accepts prompt and returns response.

## Testable Deliverable

`xor -p "hello"` launches agent with mock provider, returns LLM response. `xor -p "read file"` reads a file and returns content.

## Dependencies

Previous snowball phases must be complete before this phase starts.

## Packages

```
xor-agent/: agent.go, agent_option.go, system_prompt.go, lifecycle.go, tools/tool.go, tools/registry.go, tools/read.go, tools/truncation.go. xor-cli/: main.go, flags.go, modes/print.go
```

## Key Interfaces & Types

```go
Agent { Prompt(ctx, msg) -> Response }, Tool { Name(), Execute(ctx, args) -> Result }, ToolRegistry { Register(), Get(), List() }, SessionStore { Create(), Open(), Save() }
```

## Test Plan

go test ./xor-agent/... with MockProvider. Manual: xor -p "list .go files" uses read+grep+find.

## References

- [[xor-agent-loop]]
- [[xor-tool-system]]
- [[xor-session-management]]
- [[*xor-* specs from concept pages]]
