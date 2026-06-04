---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# Snowball Phase 8: Skills, Prompts & Context Files

**Layer:** [[xor-agent]] (Agent Framework)
**Methodology:** Snowball — this phase ends with a testable deliverable.

## Goal

SKILL.md loading from ~/.agents/skills/ and .agents/skills/ (Pi-compatible), progressive disclosure, prompt templates with positional args, AGENTS.md/CLAUDE.md directory walk.

## Testable Deliverable

Session with skill loading produces correct system prompt with skill descriptions. @-template expansion works. Context files from parent directories are collected.

## Dependencies

Previous snowball phases must be complete before this phase starts.

## Packages

```
xor-agent/skills/: skill.go, loader.go (discovery from 3 sources, progressive disclosure). xor-agent/prompts/: template.go, loader.go. xor-agent/context/: discovery.go (AGENTS.md walk, SYSTEM.md override, APPEND_SYSTEM.md append).
```

## Key Interfaces & Types

```go
Skill { Name, Description, Path, Frontmatter }. SkillLoader { LoadAll(scopes) -> []Skill, InjectDescriptions(skills, prompt) -> prompt }. TemplateLoader { Expand(name, args) -> string }
```

## Test Plan

Create test SKILL.md in ~/.agents/skills/test-skill/. Verify skill description appears in system prompt. Verify /skill:test-skill loads full content.

## References

- [[xor-agent-loop]]
- [[xor-tool-system]]
- [[xor-session-management]]
- [[*xor-* specs from concept pages]]
