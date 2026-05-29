---
type: concept
status: active
created: 2026-05-29
---

# Three-Layer Architecture

The three-layer concentric architecture pattern used by [[pi-coding-agent]] and adopted by [[caloric]].

## Structure

The layers wrap each other concentrically, each building on the one below:

```
┌─────────────────────────────┐
│   CLI Layer (caloric-cli)   │ ← Terminal interface, interactive & non-interactive modes
│  ┌───────────────────────┐  │
│  │ Agent Layer (caloric) │  │ ← Agent harness: tools, sessions, agent logic
│  │ ┌─────────────────┐   │  │
│  │ │ LLM Layer       │   │  │ ← Core LLM toolkit: providers, messages, streaming
│  │ │ (caloric-llm)   │   │  │
│  │ └─────────────────┘   │  │
│  └───────────────────────┘  │
└─────────────────────────────┘
```

## Benefits

- **Separation of concerns** — Each layer has a clear responsibility
- **Reusability** — The LLM library and agent framework can be used independently
- **Testability** — Lower layers can be tested without upper layers
- **Embedding** — The agent can be embedded in other applications via the agent layer

## In Pi

Pi implements this as:
- `@earendil-works/pi-ai` — Core LLM toolkit
- `@earendil-works/pi-agent-core` — Agent framework ([[agent-harness]])
- `@earendil-works/pi-coding-agent` — CLI with TUI

## Related

- [[caloric]] — Project adopting this pattern
- [[pi-coding-agent]] — Original implementation
- [[agent-harness]] — The middle layer
- [[llm-library]] — The bottom layer
