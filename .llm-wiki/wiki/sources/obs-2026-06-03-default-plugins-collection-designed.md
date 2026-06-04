---
type: source
title: "Observation: Default plugins collection designed"
slug: obs-2026-06-03-default-plugins-collection-designed
status: observation
created: 2026-06-03
updated: 2026-06-03
relevance: high
observed_at: 2026-06-03T21:47:01.179Z
tags: ["xor", "extensions", "architecture", "plugins", "sandbox"]
source_context: "Designing the default plugins collection for xor agent"
---
# ⭐ Observation: Default plugins collection designed
Designed the "default plugins collection" for xor — a set of bundled extension binaries that ship alongside the xor agent but are NOT compiled into it. The collection includes: sandbox-local (default no-isolation sandbox provider), sandbox-docker (speculative Docker provider), tool-edit (read, write, edit, grep, find, ls), and tool-bash (bash execution). Each has a full specification at .ai/proposals/003-default-plugins-and-sandbox.md. Core architectural decisions: (1) Extensions use the Context API for I/O which proxies through the agent's sandbox provider, not direct os calls. (2) The sandbox provider is itself an extension (loaded via the same JSONL subprocess protocol), not compiled into the agent. (3) The Extension SDK sends JSONL system/* calls back to the agent for all I/O operations. (4) Default plugins live in xor/extensions/ in the source tree, compiled to share/xor/extensions/ on install, and embedded via //go:embed in ship mode. (5) A phased migration from compiled-in tools (current design) to extension-based tools.
*Relevance: high*

*Context: Designing the default plugins collection for xor agent*

*Tags: xor extensions architecture plugins sandbox*
---
*Observed: 2026-06-03T21:47:01.179Z*