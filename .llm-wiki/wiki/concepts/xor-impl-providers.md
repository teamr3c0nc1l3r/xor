---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# Snowball Phase 11: Additional LLM Providers

**Layer:** [[xor-agent]] (Agent Framework)
**Methodology:** Snowball — this phase ends with a testable deliverable.

## Goal

OpenAI Responses API provider, Google Gemini provider. Config-driven custom providers via baseUrl + api + models.

## Testable Deliverable

`xor -p "hello" --provider openai` works. `xor -p "hello" --provider google` works. Custom provider via config works.

## Dependencies

Previous snowball phases must be complete before this phase starts.

## Packages

```
xor-llm/openai/: provider.go, converter.go. xor-llm/google/: provider.go, converter.go. xor-llm/custom/: (config-driven from settings).
```

## Key Interfaces & Types

```go
undefined
```

## Test Plan

Manual: test each provider with real API keys. Unit: converter tests for type mapping.

## References

- [[xor-agent-loop]]
- [[xor-tool-system]]
- [[xor-session-management]]
- [[*xor-* specs from concept pages]]