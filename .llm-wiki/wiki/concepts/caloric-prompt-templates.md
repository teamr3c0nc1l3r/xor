---
type: concept
status: draft
created: 2026-05-29
layer: agent
parent: caloric-agent
---

# caloric-agent: Prompt Templates

**Layer:** [[caloric-agent]] (Agent Framework)
**Source:** [[pi-feature-spec]] §10 — Prompt Templates

Reusable Markdown snippets that expand into full prompts via `/command`.

## Format

```markdown
---
description: Review staged git changes
argument-hint: "<PR-URL>"
---
Review the staged changes. Focus on:
- Bugs and logic errors
- Security issues
```

- Filename becomes command name: `review.md` → `/review`
- `description` shown in autocomplete
- `argument-hint` shown when typing

## Arguments

| Syntax | Meaning |
|--------|---------|
| `$1`, `$2` | Positional args |
| `$@` or `$ARGUMENTS` | All args joined |
| `${@:N}` | Args from position N |
| `${@:N:L}` | L args starting at N |

## Discovery

| Scope | Path |
|-------|------|
| Global | `~/.caloric/prompts/` |
| Project | `.caloric/prompts/` |
| Config | `prompts` array |

## Loading

```go
type PromptTemplate struct {
    Name        string
    Description string
    ArgHint     string
    Content     string
    Path        string
}

type PromptLoader struct { ... }
func (l *PromptLoader) LoadAll() ([]PromptTemplate, error)
func (l *PromptLoader) Expand(name string, args []string) (string, error)
```

## References

- [[pi-feature-spec]] §10
- [[caloric-skill-system]]
- [[caloric-agent-loop]]
