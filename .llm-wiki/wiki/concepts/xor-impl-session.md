---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# Snowball Phase 3: Session Storage (Turso)

**Layer:** [[xor-agent]] (Agent Framework)
**Methodology:** Snowball — this phase ends with a testable deliverable.

## Goal

Turso embedded database for session persistence. Session create/open/save, tree navigation (id/parentId), first-class JSONL export.

## Testable Deliverable

Start session, exit, resume - messages preserved. Session tree supports branching. JSONL export for human reading.

## Dependencies

Previous snowball phases must be complete before this phase starts.

## Packages

```
xor-agent/session/: session.go, store.go (SessionStore interface), store_turso.go, store_jsonl.go, entry.go, tree.go
```

## Key Interfaces & Types

```go
SessionStore { Create(cwd) -> Session, Open(path) -> Session, Save(Session), List(dir) -> []SessionSummary, Find(id) -> Session }. Session { ID, ParentID, Messages, Metadata, CreatedAt }
```

## Test Plan

go test ./xor-agent/session/... with Turso in-memory. Manual: xor -p "hello" -> xor -r (resume) -> previous messages appear.

## References

- [[xor-agent-loop]]
- [[xor-tool-system]]
- [[xor-session-management]]
- [[*xor-* specs from concept pages]]
