---
type: concept
status: draft
created: 2026-05-29
layer: agent
parent: xor-agent
---

# xor-agent: Context Files

**Layer:** [[xor-agent]] (Agent Framework)
**Source:** [[pi-feature-spec]] §18 — Context Files

Context files inject project-specific instructions into every session. Xor loads `AGENTS.md` (or `CLAUDE.md`) from parent directories.

## Discovery

```
Current directory and parent directories (walking up):
  ./AGENTS.md
  ./CLAUDE.md
  ~/.xor/AGENTS.md           (global)
```

Loading merges all found files into the system prompt.

## System Prompt Override

| File | Effect |
|------|--------|
| `.xor/SYSTEM.md` | Replaces default system prompt entirely |
| `.xor/APPEND_SYSTEM.md` | Appends to system prompt (after defaults, skills) |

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
    // Also check ~/.xor/AGENTS.md
}

func (l *ContextFileLoader) LoadSystemOverride() (replace string, append string) {
    // Check .xor/SYSTEM.md and .xor/APPEND_SYSTEM.md
}
```

## References

- [[pi-feature-spec]] §18
- [[xor-agent-loop]]
- [[xor-configuration]]
