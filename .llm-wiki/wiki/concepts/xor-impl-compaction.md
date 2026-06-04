---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# Snowball Phase 4: Compaction & Context Management

**Layer:** [[xor-agent]] (Agent Framework)
**Methodology:** Snowball — this phase ends with a testable deliverable.

## Goal

Auto-compaction triggered when context is full, manual /compact command, structured summary format (Goal/Progress/Decisions/Next Steps), file tracking across compactions.

## Testable Deliverable

Long conversation auto-triggers compaction. /compact command produces structured summary. File ops accumulate across compactions.

## Dependencies

Previous snowball phases must be complete before this phase starts.

## Packages

```
xor-agent/: compaction.go, compaction_watcher.go. xor-agent/filetracking.go (FileOps struct, accumulateFileOps).
```

## Key Interfaces & Types

```go
Compactor { ShouldCompact(messages, config) -> bool, Compact(messages, llm) -> []Message, Summarize(turns, llm) -> Summary }. FileTracker { TrackRead(path), TrackModified(path), Snapshot() -> FileOps }
```

## Test Plan

go test ./xor-agent/... with mock LLM summarizer. Manual: fill context window, observe auto-compaction event.

## References

- [[xor-agent-loop]]
- [[xor-tool-system]]
- [[xor-session-management]]
- [[*xor-* specs from concept pages]]
