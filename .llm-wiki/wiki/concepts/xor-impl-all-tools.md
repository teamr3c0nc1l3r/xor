---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# Snowball Phase 2: All Built-in Tools

**Layer:** [[xor-agent]] (Agent Framework)
**Methodology:** Snowball — this phase ends with a testable deliverable.

## Goal

All 7 tools (read, write, edit, bash, grep, find, ls) with operations interfaces, factory constructors, mutation queue, diff engine.

## Testable Deliverable

All 7 tools work from print mode. Edit tool can apply multi-edit patches. Mutation queue prevents concurrent write races.

## Dependencies

Previous snowball phases must be complete before this phase starts.

## Packages

```
xor-agent/tools/: operations.go (ReadOps, WriteOps, BashOps, etc.), diff.go, worker_pool.go, mutation_queue.go, path.go, write.go, edit.go, bash.go, grep.go, find.go, ls.go. tools/toolset.go (bulk constructors).
```

## Key Interfaces & Types

```go
ReadOperations { ReadFile(), Access() }, WriteOperations { WriteFile(), Mkdir() }, EditOperations { ReadFile(), WriteFile(), Access() }, BashOperations { Exec() }, GrepOperations { IsDirectory(), ReadFile() }, FindOperations { Exists(), Glob() }, LsOperations { Exists(), Stat(), Readdir() }
```

## Test Plan

go test ./xor-agent/tools/... with MockOps. Manual: xor -p "edit main.go to add LICENSE header" applies edit via CLI.

## References

- [[xor-agent-loop]]
- [[xor-tool-system]]
- [[xor-session-management]]
- [[*xor-* specs from concept pages]]
