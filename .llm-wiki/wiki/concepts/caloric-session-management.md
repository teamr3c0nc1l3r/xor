---
type: concept
status: draft
created: 2026-05-29
layer: agent
parent: caloric-agent
---

# caloric-agent: Session Management

**Layer:** [[caloric-agent]] (Agent Framework)
**Source:** [[pi-feature-spec]] §4 — Session Management

Sessions persist conversation history with a tree structure for branching.

## Session Format

JSONL (JSON Lines) with tree structure via `id`/`parentId`.

```json
{"type":"session","version":1,"id":"uuid","timestamp":"...","cwd":"/path"}
{"type":"message","id":"a1b2c3d4","parentId":null,"timestamp":"...","message":{...}}
{"type":"message","id":"b2c3d4e5","parentId":"a1b2c3d4","timestamp":"...","message":{...}}
```

## Entry Types

| Entry | Purpose |
|-------|---------|
| SessionHeader | File metadata (version, cwd, session ID) |
| MessageEntry | User/Assistant/ToolResult messages |
| ModelChangeEntry | Mid-session model switch |
| ThinkingChangeEntry | Mid-session thinking level change |
| CompactionEntry | Context summary |
| BranchSummaryEntry | Branch switch context |
| SessionInfoEntry | Display name |

## Session Manager

```go
type SessionStore interface {
    Create(cwd string) (*Session, error)
    Open(path string) (*Session, error)
    Save(session *Session) error
    List(cwd string) ([]SessionID, error)
    ContinueRecent(cwd string) (*Session, error)
}

type Session struct {
    ID        SessionID
    Version   int
    CreatedAt time.Time
    UpdatedAt time.Time
    Cwd       string
    Entries   []Entry
    LeafID    string
    Name      string
}
```

## Session Commands

| Command | Action | Priority |
|---------|--------|----------|
| /resume | Browse/select past sessions | Must-have |
| /new | Start fresh session | Must-have |
| /name | Set display name | Must-have |
| /session | Show session info (tokens, cost) | Must-have |
| /tree | Navigate branches | Must-have |
| /fork | New session from older prompt | Should-have |
| /clone | Duplicate branch | Nice-to-have |
| /export | Export to HTML | Nice-to-have |

## Branching

- Entries form a tree via `parentId`
- `/tree` lets you jump to any previous point
- Abandoned branches can be summarized (see [[caloric-compaction]])
- Labels/bookmarks for navigation

## Storage

```yaml
session:
  dir: "~/.caloric/sessions"     # default
  autoSave: true
```

Sessions organized by working directory (path-hashed).

## References

- [[pi-feature-spec]] §4
- [[caloric-agent-loop]]
- [[caloric-compaction]]
