---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# Snowball Phase 0: Core Types & Provider

**Layer:** [[xor-agent]] (Agent Framework)
**Methodology:** Snowball — this phase ends with a testable deliverable.

## Goal

Foundation layer: Go workspace, xor-llm module, core types, Provider interface, Anthropic provider, mock provider for testing.

## Testable Deliverable

`xor-llm` module compiles. Unit tests with MockProvider pass. Can make a real Anthropic API call via library.

## Dependencies

Previous snowball phases must be complete before this phase starts.

## Packages

```
xor-llm/: types.go, provider.go, thinking.go, model.go, model_registry.go, anthropic/provider.go, anthropic/converter.go
```

## Key Interfaces & Types

```go
Provider { Name(), Models(), Complete(), CompleteStream() }, ModelRegistry { Find() }
```

## Test Plan

go test ./xor-llm/... - run MockProvider tests. Integration: xor-llm-anthropic-example with real API key.

## References

- [[xor-agent-loop]]
- [[xor-tool-system]]
- [[xor-session-management]]
- [[*xor-* specs from concept pages]]
