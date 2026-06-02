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

3. **Key design directions decided so far:**
   - Written in Go (single binary, strong CLI ecosystem)
   - Three-layer concentric architecture (LLM lib → Agent → CLI)
   - Config: YAML (~/.caloric/config.yaml + per-project override)
   - Session format: JSONL with tree branching (Pi-style)

4. **Open questions remaining for future proposals:**
   - Extension system approach (subprocess? WASM? config-driven?)
   - TUI library choice
   - LLM provider SDK strategy (official Go SDKs vs raw HTTP)
   - Token counting approach

**No code has been written yet.** Project is in pure planning phase.
*Category: architecture*
---
*Captured: 2026-05-29*
## Related
_Add links to related pages._