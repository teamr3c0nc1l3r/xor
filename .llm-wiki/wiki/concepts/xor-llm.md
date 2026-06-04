---
type: concept
status: draft
layer: llm
parent: xor
---

# xor-llm

**Layer:** LLM Library — the bottom layer of xor's [[three-layer-architecture]].

xor-llm provides a unified Go interface for interacting with LLM providers, including provider abstraction, message construction, streaming, token counting, and thinking support.

## Subsystems

| Subsystem | Description | Priority | Status |
|-----------|-------------|----------|--------|
| [[xor-llm-provider-system]] | Provider interface, registry, auth, custom providers | Must-have | Spec |
| [[xor-llm-model-system]] | Model type, registry, built-in list, shorthand resolution | Must-have | Spec |
| [[xor-llm-message-types]] | ContentBlock types, Request/Response, streaming, tool format | Must-have | Spec |
| [[xor-llm-thinking]] | 6 thinking levels, per-provider budgets, model flags | Should-have | Spec |

## References

- [[xor]] — Project entity
- [[xor-agent]] — Agent framework layer
- [[xor-cli]] — CLI layer
- [[pi-feature-spec]] — Pi feature audit
