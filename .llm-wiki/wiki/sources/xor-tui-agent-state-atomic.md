---
type: source
title: "TUI footer uses atomic.Int32 for lock-free agent state reads"
slug: xor-tui-agent-state-atomic
status: insight
created: 2026-06-04
updated: 2026-06-04
category: architecture
---
# TUI footer uses atomic.Int32 for lock-free agent state reads
The TUI footer reads AgentState via atomic.LoadInt32() — no mutex needed. The agent goroutine writes state transitions via atomic.StoreInt32(). State transitions bubble to the TUI via two mechanisms: (1) streaming events on AgentOutputCh carry state metadata alongside content, and (2) the TUI reads agent.State() directly on each render tick. This avoids the common Go+TUI antipattern of mutex contention between the agent loop and the Bubble Tea render loop. See docs/PASS3-PACKAGING-SHIP.md §6 and IMPLEMENTATION-PLAN.md §7.
*Category: architecture*
---
*Captured: 2026-06-04*
## Related
_Add links to related pages._