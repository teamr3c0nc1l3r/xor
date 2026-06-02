---
type: source
title: "18 subsystem spec pages created across three tiers"
slug: caloric-subsystem-specs-created
status: insight
created: 2026-05-29
updated: 2026-05-29
category: architecture
---
# 18 subsystem spec pages created across three tiers
Created 18 detailed subsystem spec pages for [[caloric]] across all three layers, based on the [[pi-feature-spec]] audit of [[pi-coding-agent]]. Each page defines the interfaces, data types, configuration, and priority for the Caloric implementation.

**Tier 1 — caloric-llm (4 specs):**
- [[caloric-llm-provider-system]] — Provider interface, registry, auth, launch providers
- [[caloric-llm-model-system]] — Model type, registry, built-in model list
- [[caloric-llm-message-types]] — ContentBlock, Message, Request/Response, streaming, tool format
- [[caloric-llm-thinking]] — 6 thinking levels, per-provider mapping, budgets

**Tier 2 — caloric-agent (8 specs):**
- [[caloric-agent-loop]] — Core loop, agent state, system prompt build order
- [[caloric-session-management]] — JSONL tree format, branching, session commands
- [[caloric-tool-system]] — Tool interface, 7 built-in tools, truncation, mutation queue
- [[caloric-compaction]] — Auto/manual compaction, structured summaries, file tracking
- [[caloric-skill-system]] — Agent Skills standard, progressive disclosure
- [[caloric-prompt-templates]] — Markdown snippets with positional args
- [[caloric-context-files]] — AGENTS.md/CLAUDE.md parent directory walk
- [[caloric-file-tracking]] — Cumulative file ops across compactions

**Tier 3 — caloric-cli (9 specs):**
- [[caloric-cli-modes]] — Interactive, print, JSON, RPC, SDK
- [[caloric-cli-interface]] — Flag system, file args, pipe, env vars
- [[caloric-editor]] — @-completion, multi-line, !bash, external editor
- [[caloric-output-display]] — Markdown, syntax highlighting, diffs, tool boxes, footer
- [[caloric-configuration]] — Three-layer config (default→global→project→CLI)
- [[caloric-theme-system]] — 51 color tokens, JSON format, hot reload
- [[caloric-keybindings]] — Editor, app, session, tree navigation keybinds
- [[caloric-message-queue]] — Steering + follow-up message delivery
- [[caloric-auto-retry]] — Transient error retry with exponential backoff

Every spec links back to [[pi-feature-spec]] for traceability. The [[caloric]] entity page now has a full subsystem table.
*Category: architecture*
---
*Captured: 2026-05-29*
## Related
_Add links to related pages._