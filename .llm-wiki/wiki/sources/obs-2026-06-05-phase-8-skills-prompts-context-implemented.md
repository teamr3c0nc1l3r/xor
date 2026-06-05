---
type: source
title: "Observation: Phase 8: Skills, Prompts & Context implemented"
slug: obs-2026-06-05-phase-8-skills-prompts-context-implemented
status: observation
created: 2026-06-05
updated: 2026-06-05
relevance: high
observed_at: 2026-06-05T01:02:57.057Z
tags: ["xor", "phase-8", "skills", "prompts", "context"]
---
# ⭐ Observation: Phase 8: Skills, Prompts & Context implemented
Implemented Phase 8 of xor: Skills, Prompts & Context file loaders.

Created 3 Go packages under xor-agent:
- `skills/` — Skill type (`skill.go`) and SkillLoader (`loader.go`) with YAML frontmatter parsing, discovery from 4 directories (~/.agents/skills/, .agents/skills/, ~/.xor/skills/, .xor/skills/), caching, and InjectDescriptions for system prompt injection
- `prompts/` — PromptTemplate type (`template.go`) and PromptLoader (`loader.go`) with discovery from ~/.xor/prompts/ and .xor/prompts/, positional argument expansion ($1, $2, $@), heading-based description extraction
- `context/` — ContextFile type and ContextFileLoader (`context_file.go`) with upward directory walk discovery, three semantic kinds (replace/append/info) for SYSTEM.md, APPEND_SYSTEM.md, AGENTS.md, CLAUDE.md, PROJECT_SYSTEM.md

All packages have unit tests using temp directories and fixture files. Added gopkg.in/yaml.v3 dependency. 46 tests across 3 packages all passing.
*Relevance: high*

*Tags: xor phase-8 skills prompts context*
---
*Observed: 2026-06-05T01:02:57.057Z*