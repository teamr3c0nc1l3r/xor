---
type: concept
status: draft
created: 2026-05-29
layer: agent
parent: caloric-agent
---

# caloric-agent: Skill System

**Layer:** [[caloric-agent]] (Agent Framework)
**Source:** [[pi-feature-spec]] §9 — Skill System

Skills are self-contained capability packages following the Agent Skills standard. They provide specialized workflows, setup instructions, and reference docs for specific tasks.

## SKILL.md Format

```markdown
---
name: my-skill
description: What this skill does and when to use it.
---

# My Skill

## Setup
```bash
npm install
```

## Usage
Follow these steps...
```

## How Skills Work

1. At startup, scan skill directories and index name + description
2. Descriptions are injected into system prompt
3. When a task matches, the agent `read`s the full SKILL.md
4. The agent follows instructions, using relative paths to scripts/assets

## Discovery Locations

| Scope | Path |
|-------|------|
| Global | `~/.caloric/skills/`, `~/.agents/skills/` |
| Project | `.caloric/skills/`, `.agents/skills/` |
| Config | `skills` array in settings |

## Skill Commands

Skills register as `/skill:name` commands, accessible in interactive mode.

```bash
/skill:web-search "query"
/skill:pdf-tools extract
```

## Frontmatter

| Field | Required | Description |
|-------|----------|-------------|
| name | Yes | 1-64 chars, lowercase alphanumeric + hyphens |
| description | Yes | Max 1024 chars |
| license | No | License reference |
| compatibility | No | Environment requirements |

## Loading

```go
type Skill struct {
    Name        string
    Description string
    Dir         string      // Absolute path to skill directory
    Content     string      // Full SKILL.md content (loaded on demand)
}

type SkillLoader struct { ... }
func (l *SkillLoader) LoadAll() ([]Skill, error)
func (l *SkillLoader) Find(name string) (*Skill, error)
func (l *SkillLoader) InjectSystemPrompt(prompt string, skills []Skill) string
```

## References

- [[pi-feature-spec]] §9
- [[caloric-agent-loop]]
