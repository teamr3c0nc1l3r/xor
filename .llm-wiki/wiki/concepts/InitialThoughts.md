---
type: concept
status: active
created: 2026-05-29
title: Initial Thoughts
---

# Initial Thoughts

**Audience:** [[xor]] project planning. This document captured the initial vision for the xor project.

## Original Prompt

The xor project began as a conversation about building an AI coding agent and framework in Go, inspired by [[pi-coding-agent]]'s three-layer design.

## Key Decisions

- **Language:** Go (not TypeScript) — single binary distribution, no runtime dependencies, strong performance
- **Architecture:** Three-layer concentric design (xor-llm -> xor-agent -> xor-cli) matching [[pi-coding-agent]]
- **LLM Wiki:** Project knowledge tracked in an Obsidian-compatible markdown wiki at .llm-wiki/
- **Pi references:** Pi's GitHub codebase captured under .ai/references for architectural inspiration

## References

- [[xor]] — The xor project
- [[pi-coding-agent]] — Primary inspiration
- [[three-layer-architecture]] — Core architectural pattern
- [[SRC-2026-05-29-005]] — Scout footprint inventory
