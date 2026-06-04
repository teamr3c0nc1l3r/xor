---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# Snowball Phase 10: TUI Editor & Output Polish

**Layer:** [[xor-agent]] (Agent Framework)
**Methodology:** Snowball — this phase ends with a testable deliverable.

## Goal

@ file fuzzy completion, !/!! shell commands, Ctrl+G external editor, diff highlighting, image rendering (nice-to-have), collapsible tool boxes, color themes.

## Testable Deliverable

Full interactive experience: @ completion finds files, !bash runs shell command, diffs are highlighted, themes change UI colors.

## Dependencies

Previous snowball phases must be complete before this phase starts.

## Packages

```
xor-cli/tui/editor/: completion.go (fuzzy @ refs), shell.go (! and !!), external.go (Ctrl+G editor). xor-cli/tui/view/: diff.go, image.go. xor-cli/theme.go (51-token JSON theme loading).
```

## Key Interfaces & Types

```go
undefined
```

## Test Plan

Manual: @ press Tab shows completions. !npm test runs and outputs. Ctrl+G opens $EDITOR. Theme file changes instantly reflected.

## References

- [[xor-agent-loop]]
- [[xor-tool-system]]
- [[xor-session-management]]
- [[*xor-* specs from concept pages]]
