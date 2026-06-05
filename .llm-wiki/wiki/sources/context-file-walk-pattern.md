---
type: source
title: "Context file upward walk with three semantic kinds"
slug: context-file-walk-pattern
status: insight
created: 2026-06-05
updated: 2026-06-05
category: architecture
---
# Context file upward walk with three semantic kinds
The context file loader uses an **upward directory walk** from cwd to root, discovering SYSTEM.md (replace), APPEND_SYSTEM.md (append), and AGENTS.md/CLAUDE.md/PROJECT_SYSTEM.md (info). The replace kind uses the closest-to-cwd file; append and info kinds are concatenated root-to-cwd. This mirrors Pi's AGENTS.md routing and gives project hierarchies override semantics. Implemented in [[sources/obs-2026-06-05-phase-8-skills-prompts-context-implemented.md]].
*Category: architecture*
---
*Captured: 2026-06-05*
## Related
_Add links to related pages._