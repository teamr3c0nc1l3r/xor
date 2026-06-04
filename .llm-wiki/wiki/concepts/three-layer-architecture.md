---
type: concept
status: active
created: 2026-05-29
---

# Three-Layer Architecture

The three-layer concentric architecture pattern used by [[pi-coding-agent]] and adopted by [[xor]].

## Structure

The layers wrap each other concentrically, each building on the one below:

```mermaid
graph TD
    subgraph XORCLI["CLI Layer (xor-cli) — Terminal interface, interactive and non-interactive modes"]
        subgraph XORAGT["Agent Layer (xor-agent) — Agent harness: tools, sessions, agent logic"]
            subgraph XORLLM["LLM Layer (xor-llm) — Core LLM toolkit: providers, messages, streaming"]
                LLM_CORE["xor-llm"]
            end
            AGT_CORE["xor-agent"]
        end
        CLI_CORE["xor-cli"]
    end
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

- [[xor]] — Project adopting this pattern
- [[pi-coding-agent]] — Original implementation
- [[agent-harness]] — The middle layer
- [[llm-library]] — The bottom layer
