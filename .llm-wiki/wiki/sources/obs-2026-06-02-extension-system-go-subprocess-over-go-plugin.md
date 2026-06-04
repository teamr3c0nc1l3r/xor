---
type: source
title: "Observation: Extension system: Go subprocess over Go plugin"
slug: obs-2026-06-02-extension-system-go-subprocess-over-go-plugin
status: observation
created: 2026-06-02
updated: 2026-06-02
relevance: high
observed_at: 2026-06-02T17:22:29.324Z
tags: ["extensions", "architecture", "decision"]
source_context: "LLM Week brainstorm - profile/extension/ship/sandbox architecture design"
---
# ⭐ Observation: Extension system: Go subprocess over Go plugin
Chose subprocess JSONL protocol over Go plugin package for extensions. Rationale: Go plugins can't be unloaded (memory leak on hot reload), require identical build environment (same Go version + module deps), and are Linux-only in practice. Subprocess approach works identically across all platforms, supports true hot-reload (kill + restart process), and provides natural isolation (extension can't crash the agent).
*Relevance: high*

*Context: LLM Week brainstorm - profile/extension/ship/sandbox architecture design*

*Tags: extensions architecture decision*
---
*Observed: 2026-06-02T17:22:29.324Z*