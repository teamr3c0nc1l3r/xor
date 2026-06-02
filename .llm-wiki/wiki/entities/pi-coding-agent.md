---
type: entity
status: active
created: 2026-05-29
---

# Pi Coding Agent

Pi is a minimal terminal coding harness by Mario Zechner (badlogicgames), MIT-licensed. It powers the [[caloric]] project as the primary design reference.

## Architecture

Three-layer concentric architecture in the `pi-mono` monorepo:
- **@earendil-works/pi-ai** (v0.76.0) — Core LLM toolkit: provider abstraction, message types, tool format conversion, streaming
- **@earendil-works/pi-agent-core** (v0.76.0) — Agent framework: session management, tool execution, hooks, compaction
- **@earendil-works/pi-coding-agent** (v0.76.0) — CLI: TUI, print, JSON, RPC modes, extensions, skills, themes
- **@earendil-works/pi-tui** (v0.76.0) — Terminal UI components library

Written in TypeScript, published as npm packages. The CLI entry is `dist/cli.js`.

## Full Feature Inventory

See [[pi-feature-spec]] for the comprehensive audit of every feature, subsystem, and capability.

## References

- [[three-layer-architecture]]
- [[pi-feature-spec]]
- [[caloric]]
