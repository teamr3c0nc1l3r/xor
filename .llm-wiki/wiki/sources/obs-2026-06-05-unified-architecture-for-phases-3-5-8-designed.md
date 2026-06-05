---
type: source
title: "Observation: Unified architecture for Phases 3/5/8 designed"
slug: obs-2026-06-05-unified-architecture-for-phases-3-5-8-designed
status: observation
created: 2026-06-05
updated: 2026-06-05
relevance: high
observed_at: 2026-06-05T00:55:25.000Z
tags: ["architecture", "session", "extensions", "skills"]
source_context: "Architecture design for Snowball Phases 3, 5, and 8"
---
# ⭐ Observation: Unified architecture for Phases 3/5/8 designed
Designed a unified architecture covering Session Storage (Phase 3), Extensions/Go SDK (Phase 5), and Skills/Prompts/Context (Phase 8). Written to xor/docs/phase-3-5-8-architecture.md (1825 lines). Key design decisions:

- Phase 3 Session Store: FileSessionStore using JSONL format, parentId tree branching, cwd-hashed directories under ~/.xor/sessions/. Full SessionStore interface with Create/Open/Save/List/Find/Delete/Recent.

- Phase 5 Extensions: Uses JSONL over stdin/stdout (simpler than Capn Proto — avoids schema compilation). Lifecycle: LOAD→INIT→READY→SHUTDOWN. ExtensionManager with discovery, compilation, fsnotify hot reload. xor-extension/sdk provides Serve() function for extension authors. xor-sdk/go provides NewAgent/Prompt/RegisterTool for programmatic use.

- Phase 8 Skills: SkillLoader scans ~/.xor/skills/, ~/.agents/skills/, project-local dirs. Progressive disclosure — only descriptions in system prompt, full content on demand via /skill:name. TemplateLoader with $1/$2/$@ positional args. ContextFileLoader walks up dir tree for AGENTS.md/CLAUDE.md, stops at git root.

- All three phases share JSONL as core serialization format. Integration sequenced in main.go startup: config→session→extensions→skills→context→agent.

- Implementation order: Phase 3 first (independent), then Phase 5 and Phase 8 in parallel.
*Relevance: high*

*Context: Architecture design for Snowball Phases 3, 5, and 8*

*Tags: architecture session extensions skills*
---
*Observed: 2026-06-05T00:55:25.000Z*