---
type: source
title: "Pi feature audit complete — 20 subsystems mapped"
slug: pi-feature-audit-complete
status: insight
created: 2026-05-29
updated: 2026-05-29
category: research
---
# Pi feature audit complete — 20 subsystems mapped
Completed a full feature audit of [[pi-coding-agent]] v0.76.0 using direct doc reading and a scout subagent. The results are captured in [[pi-feature-spec]], a comprehensive concept page inventorying every subsystem:

1. **Agent Loop** — multi-turn LLM→tool→feedback cycle
2. **Operation Modes** — interactive, print, JSON, RPC, SDK
3. **CLI Interface** — flags, file args, pipe, env vars
4. **Session Management** — JSONL tree format, branching, fork/clone
5. **Provider System** — 20+ providers, API key + OAuth auth
6. **Thinking/Reasoning** — 6 levels, per-model support
7. **Built-in Tools** — read/write/edit/bash/grep/find/ls with truncation
8. **Extension System** — 40+ examples, 17 event hooks, full UI API
9. **Skill System** — Agent Skills standard, progressive disclosure
10. **Prompt Templates** — markdown snippets with positional args
11. **Theme System** — 51 color tokens, JSON format, hot reload
12. **Package System** — npm/git distribution of extensions+skills+themes
13. **Compaction** — auto/manual, structured summaries, extension hooks
14. **Message Queue** — steering + follow-up message delivery
15. **Input/Editor** — @-completion, images, !bash, external editor
16. **Output Display** — markdown, images, diffs, widgets, overlays
17. **Auto-Retry** — transient error recovery
18. **Configuration** — global + project + CLI + context files
19. **Keybindings** — 13 categories, custom configuration
20. **File Tracking** — cumulative read/modified files across compactions

Each feature has a priority rating (Must-have / Should-have / Nice-to-have) for [[caloric]] planning. Scout also mapped the full compiled module layout (147 JS files, 144 DTS), 40+ extension examples, and 13 SDK progressive examples.
*Category: research*
---
*Captured: 2026-05-29*
## Related
_Add links to related pages._