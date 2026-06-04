---
type: source
title: "18 subsystem spec pages created across three tiers"
slug: xor-subsystem-specs-created
status: insight
created: 2026-05-29
updated: 2026-05-29
category: architecture
---
# 18 subsystem spec pages created across three tiers
Created 18 detailed subsystem spec pages for [[xor]] across all three layers, based on the [[pi-feature-spec]] audit of [[pi-coding-agent]]. Each page defines the interfaces, data types, configuration, and priority for the Xor implementation.

**Tier 1 — xor-llm (4 specs):**
- [[xor-llm-provider-system]] — Provider interface, registry, auth, launch providers
- [[xor-llm-model-system]] — Model type, registry, built-in model list
- [[xor-llm-message-types]] — ContentBlock, Message, Request/Response, streaming, tool format
- [[xor-llm-thinking]] — 6 thinking levels, per-provider mapping, budgets

**Tier 2 — xor-agent (8 specs):**
- [[xor-agent-loop]] — Core loop, agent state, system prompt build order
- [[xor-session-management]] — JSONL tree format, branching, session commands
- [[xor-tool-system]] — Tool interface, 7 built-in tools, truncation, mutation queue
- [[xor-compaction]] — Auto/manual compaction, structured summaries, file tracking
- [[xor-skill-system]] — Agent Skills standard, progressive disclosure
- [[xor-prompt-templates]] — Markdown snippets with positional args
- [[xor-context-files]] — AGENTS.md/CLAUDE.md parent directory walk
- [[xor-file-tracking]] — Cumulative file ops across compactions

**Tier 3 — xor-cli (9 specs):**
- [[xor-cli-modes]] — Interactive, print, JSON, RPC, SDK
- [[xor-cli-interface]] — Flag system, file args, pipe, env vars
- [[xor-editor]] — @-completion, multi-line, !bash, external editor
- [[xor-output-display]] — Markdown, syntax highlighting, diffs, tool boxes, footer
- [[xor-configuration]] — Three-layer config (default→global→project→CLI)
- [[xor-theme-system]] — 51 color tokens, JSON format, hot reload
- [[xor-keybindings]] — Editor, app, session, tree navigation keybinds
- [[xor-message-queue]] — Steering + follow-up message delivery
- [[xor-auto-retry]] — Transient error retry with exponential backoff

Every spec links back to [[pi-feature-spec]] for traceability. The [[xor]] entity page now has a full subsystem table.
*Category: architecture*
---
*Captured: 2026-05-29*
## Related
_Add links to related pages._