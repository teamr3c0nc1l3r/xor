---
type: concept
status: draft
created: 2026-05-29
layer: agent
parent: caloric-agent
---

# caloric-agent: Compaction & Summarization

**Layer:** [[caloric-agent]] (Agent Framework)
**Source:** [[pi-feature-spec]] §13 — Compaction

When conversations exceed the model's context window, compaction summarizes older content while preserving recent work.

## How It Works

```
Context tokens > contextWindow - reserveTokens → trigger compaction

1. Walk backwards from newest message until keepRecentTokens budget is met
2. Collect messages before that point for summarization
3. Call LLM to produce structured summary
4. Replace old messages with summary in context
5. Append CompactionEntry to session file
```

## Config

```yaml
compaction:
  enabled: true
  reserveTokens: 16384       # Tokens to reserve for LLM response
  keepRecentTokens: 20000    # Recent tokens to keep (not summarized)
```

## Summary Format

```markdown
## Goal
[What the user is trying to accomplish]

## Progress
### Done
- [x] [Completed tasks]
### In Progress
- [ ] [Current work]

## Key Decisions
- **[Decision]**: [Rationale]

## Next Steps
1. [What should happen next]

## Files Read
- path/to/file.go

## Files Modified
- path/to/changed.go
```

## File Tracking

Compaction accumulates file operations (read/modified) across multiple compaction rounds. This preserves the full history of which files were touched.

## Split Turn Handling

When a single turn exceeds `keepRecentTokens`, the cut lands mid-turn at an assistant message. The prefix of that turn is also summarized.

## Manual Compaction

```go
func (a *Agent) Compact(customInstructions string) error
```

Via CLI: `/compact [instructions]`

## References

- [[pi-feature-spec]] §13
- [[caloric-session-management]]
- [[caloric-agent-loop]]
