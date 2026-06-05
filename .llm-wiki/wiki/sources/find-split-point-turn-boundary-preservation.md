---
type: source
title: "findSplitPoint preserves turn boundaries over strict token budget"
slug: find-split-point-turn-boundary-preservation
status: insight
created: 2026-06-05
updated: 2026-06-05
category: architecture
---
# findSplitPoint preserves turn boundaries over strict token budget
The [[xor-agent]] [[Phase 4 Compaction implementation complete|compaction]] `findSplitPoint` algorithm prioritizes keeping complete user→assistant turns over strictly adhering to `KeepRecentTokens` budget. When an assistant message exceeds the remaining budget, it's kept anyway along with its preceding user message. This means the kept portion can exceed `KeepRecentTokens` — an intentional trade-off to avoid mid-conversation breaks. The algorithm only splits at user message boundaries with `i > 0`; messages in the first turn (index 0) are always kept even when over budget, deferring compaction to the next cycle when more messages accumulate.
*Category: architecture*
---
*Captured: 2026-06-05*
## Related
_Add links to related pages._