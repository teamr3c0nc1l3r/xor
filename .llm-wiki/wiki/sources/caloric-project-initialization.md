---
type: source
title: "Caloric project initialized from InitialThoughts.md"
slug: caloric-project-initialization
status: insight
created: 2026-05-29
updated: 2026-05-29
category: architecture
---
# Caloric project initialized from InitialThoughts.md
Initialized the [[caloric]] project from scratch based on [[InitialThoughts]]. Set up:

1. **LLM Wiki** — bootstrapped with 4 Pi reference sources (README, package.json, architecture overview, GitHub page stub), 3 concept pages ([[three-layer-architecture]], [[agent-harness]], [[llm-library]]), and 1 entity page ([[caloric]]).

2. **Architecture proposal** — `.ai/proposals/001-architecture-overview.md` documents the three-layer Go architecture patterned after [[pi-coding-agent]]'s concentric design.

3. **Go workspace** — `go.work` with three modules:
   - `caloric-llm` — Core types (Message, ContentBlock, Tool, Provider interface), registry
   - `caloric-agent` — Agent harness (Agent, Session with Store, Hooks)
   - `caloric-cli` — CLI entry point with mode scaffolding (interactive, print, JSON, RPC)

All three modules compile. Key design decisions: Go over TypeScript for single-binary distribution, YAML config over JSON, JSONL session format matching Pi's tree-branching approach. Extension system approach (subprocess/WASM/config-driven) remains an open question for Phase 4.

Current commit: `94f4969` on `main`.
*Category: architecture*
---
*Captured: 2026-05-29*
## Related
_Add links to related pages._