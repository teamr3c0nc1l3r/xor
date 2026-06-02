---
type: concept
status: draft
created: 2026-05-29
layer: agent
parent: caloric-agent
---

# caloric-agent: Context Files

**Layer:** [[caloric-agent]] (Agent Framework)
**Source:** [[pi-feature-spec]] §18 — Context Files

Context files inject project-specific instructions into every session. Caloric loads `AGENTS.md` (or `CLAUDE.md`) from parent directories.

## Discovery

```
Current directory and parent directories (walking up):
  ./AGENTS.md
  ./CLAUDE.md
  ~/.caloric/AGENTS.md           (global)
```

Loading merges all found files into the system prompt.

## System Prompt Override

| File | Effect |
|------|--------|
| `.caloric/SYSTEM.md` | Replaces default system prompt entirely |
| `.caloric/APPEND_SYSTEM.md` | Appends to system prompt (after defaults, skills) |

## Config

```yaml
contextFiles:
  enabled: true
  disable: false     # --no-context-files equivalent
```

CLI: `--no-context-files` to skip loading entirely.

## Implementation

```go
type ContextFileLoader struct {
    cwd string
}

func (l *ContextFileLoader) Load() []string {
    // Walk up from cwd to root, collect AGENTS.md and CLAUDE.md
    // Also check ~/.caloric/AGENTS.md
}

func (l *ContextFileLoader) LoadSystemOverride() (replace string, append string) {
    // Check .caloric/SYSTEM.md and .caloric/APPEND_SYSTEM.md
}
```

## References

- [[pi-feature-spec]] §18
- [[caloric-agent-loop]]
- [[caloric-configuration]]
