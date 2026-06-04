# Changelog

All notable changes to the xor project are tracked here.

## [Unreleased]

### Spec Phase — Wiki & Architecture

#### Added
- Project renamed from `caloric` to `xor` — all wiki pages, entities, and sources migrated
- 18 subsystem spec pages across all three layers (llm, agent, cli)
- `xor-plugin-sandbox-provider` — sandbox provider extension type design (draft)
- `xor-default-plugins` — default plugin collection design (draft)
- `xor-plugin-sandbox-architecture` — plugin-based sandbox overview (draft)
- `xor-tool-system-architecture` — deep-dive on tool type system & operations plugin pattern (draft)
- `xor-agent`, `xor-cli`, `xor-llm` — layer index pages with full subsystem tables
- `InitialThoughts` — concept page for project origin story
- `AGENTS.md` — project context file with architecture overview and workflow guidance
- `CHANGELOG.md` — this file
- `pi-feature-spec` — complete Pi v0.76.0 feature audit (20 subsystems)
- `pi-vs-xor-modularity-comparison` — comprehensive comparison document
- Mermaid diagrams replacing ASCII art across 8 concept pages

#### Changed
- `xor-sandbox-integration` — status changed from draft to speculative (future backlog)
- All `caloric-*` pages renamed to `xor-*` (44+ pages)
- All ASCII art architecture diagrams converted to validated Mermaid
- Wiki lint orphans and cross-references cleaned up

#### Removed
- `caloric` entity, concept, and source pages (renamed to xor)
- Embedded gVisor sandbox from core architecture (moved to plugin-based via extensions)

### [2026-05-29] — Project Initialization

#### Added
- Initial project scaffold with `.ai/` directory
- `InitialThoughts.md` — project vision
- `001-architecture-overview.md` — three-layer architecture proposal
- LLM Wiki bootstrapped with Pi reference sources
- Two commits: "Initial commit" and "Sync"
