---
type: entity
status: active
created: 2026-05-29
---

# Caloric

**Caloric** is an AI coding agent and framework for building AI coding agents, written in Go. It is heavily inspired by [Pi]([[pi-coding-agent]])'s three-layer architecture.

## Architecture

Caloric follows Pi's concentric three-layer design:

1. **caloric-llm** — Core LLM library (Go library for interacting with LLM providers)
2. **caloric-agent** — Agent framework (harness that provides tools, sessions, and agent logic)
3. **caloric-cli** — Coding agent CLI (terminal interface wrapping the agent)

## Planned Features

- Written entirely in Go
- Three-layer architecture (LLM library → Agent framework → CLI)
- Extensibility system inspired by Pi's extensions, skills, and packages
- Session management with branching
- Multiple LLM provider support
- Multiple operation modes (interactive, non-interactive, embedded)

## References

- [[pi-coding-agent]] — Primary inspiration
- [[three-layer-architecture]] — Architectural pattern used
- [[InitialThoughts]] — Initial project thoughts

## Project Location

- **Repository:** `/home/k/Git/Personal/caloric`
- **Status:** Initial planning phase
