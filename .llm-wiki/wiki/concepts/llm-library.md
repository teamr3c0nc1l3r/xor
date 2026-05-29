---
type: concept
status: active
created: 2026-05-29
---

# LLM Library

The bottom layer of the [[three-layer-architecture]]. A core library for interacting with Large Language Model providers.

## Responsibilities

- **Provider abstraction** — Unified interface for multiple LLM providers (Anthropic, OpenAI, Google, etc.)
- **Message handling** — Constructing requests, parsing responses, handling streaming
- **Token management** — Token counting, context window tracking
- **Tool format conversion** — Converting tool definitions to provider-specific formats
- **Prompt caching** — Managing Anthropic-style prompt caching

## In Pi

Implemented as `@earendil-works/pi-ai`.

## In Caloric

Will be implemented as a Go package, currently in planning phase.

## Related

- [[three-layer-architecture]]
- [[agent-harness]]
- [[caloric]]
- [[pi-coding-agent]]
