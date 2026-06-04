---
type: source
title: "xor Phase 1: two-module architecture design"
slug: xor-phase1-module-architecture
status: insight
created: 2026-06-04
updated: 2026-06-04
category: architecture
---
# xor Phase 1: two-module architecture design
Phase 1 architecture designed for [[xor]]: two new Go modules under xor/. **xor-agent** provides the core Agent struct with state machine (idle→thinking→executing→done), ToolInstance/Registry types, 3 built-in tools (read with offset/limit, bash with timeout, grep with include/exclude), and output truncation (50KB/2000 lines). **xor-cli** provides the CLI entry point with flag parsing (-p/--model/--provider/--verbose/-v) and PrintMode orchestration using OpenCode Go provider. Agent loop: call LLM → parse tool_use → execute tools → feed results → repeat until no tool calls. Thread-safe via sync.Mutex. Tests use xor-llm's MockProvider. Design document at xor/docs/phase1-architecture.md.
*Category: architecture*
---
*Captured: 2026-06-04*
## Related
_Add links to related pages._