# Xor Project Context

## Project Overview

**xor** (all lowercase) is an AI coding agent and framework for building AI coding agents, written in Go. Heavily inspired by Pi's three-layer concentric architecture (LLM library → Agent framework → CLI).

Three-layer architecture:
1. `xor-llm` — Core LLM library (provider abstraction, messages, streaming, thinking)
2. `xor-agent` — Agent framework (agent loop, tools, sessions, compaction, extensions, skills, sandbox)
3. `xor-cli` — CLI layer (modes, editor, output, config, profiles, ship pipeline)

## Key Design Decisions

- **Go over TypeScript** — Single binary distribution, no runtime deps, strong CLI perf
- **Subprocess extensions** (JSONL) over dynamic TS plugins — Go plugin package has limitations
- **Profile inheritance** — YAML profiles with `extends` + deep-merge, stackable at runtime
- **Plugin-based sandbox** — Sandbox providers are extensions, not embedded gVisor
- **Ship pipeline** — `xor ship` bakes profile + extensions + sandbox into a single binary

## Wiki

Project knowledge tracked in `.llm-wiki/wiki/` (Obsidian-compatible markdown wiki):
- `entities/` — Project entities (xor, pi-coding-agent)
- `concepts/` — Subsystem specs and architecture docs (44 concept pages)
- `sources/` — Observations, source captures, decisions

## Using Workflows

The pi-dynamic-workflows extension provides a `workflow` tool for fan-out research, multi-perspective review, and implementation planning.

- **Commit frequently** — Make small, focused commits on branches. Use the CHANGELOG to track what each branch delivers.
- **Branch naming** — Use descriptive branch names: `spec/name`, `impl/name`, `fix/name`.
- **Workflows save context** — Each `agent()` call runs in an isolated subagent session. Raw data stays in the subagent's context; only the synthesized result returns to the main conversation. `parallel()` compounds this by running independent tasks concurrently.

> The workflow tool API (`agent`, `parallel`, `pipeline`, `phase`, etc.) is documented by the pi-dynamic-workflows extension itself. Read its README or installed skill at runtime for current usage. Do not duplicate API docs here — they drift.

<!-- BEGIN BEADS INTEGRATION v:1 profile:minimal hash:ca08a54f -->
## Beads Issue Tracker

This project uses **bd (beads)** for issue tracking. Run `bd prime` to see full workflow context and commands.

### Quick Reference

```bash
bd ready              # Find available work
bd show <id>          # View issue details
bd update <id> --claim  # Claim work
bd close <id>         # Complete work
```

### Rules

- Use `bd` for ALL task tracking — do NOT use TodoWrite, TaskCreate, or markdown TODO lists
- Run `bd prime` for detailed command reference and session close protocol
- Use `bd remember` for persistent knowledge — do NOT use MEMORY.md files

## Session Completion

**When ending a work session**, you MUST complete ALL steps below. Work is NOT complete until `git push` succeeds.

**MANDATORY WORKFLOW:**

1. **File issues for remaining work** - Create issues for anything that needs follow-up
2. **Run quality gates** (if code changed) - Tests, linters, builds
3. **Update issue status** - Close finished work, update in-progress items
4. **PUSH TO REMOTE** - This is MANDATORY:
   ```bash
   git pull --rebase
   bd dolt push
   git push
   git status  # MUST show "up to date with origin"
   ```
5. **Clean up** - Clear stashes, prune remote branches
6. **Verify** - All changes committed AND pushed
7. **Hand off** - Provide context for next session

**CRITICAL RULES:**
- Work is NOT complete until `git push` succeeds
- NEVER stop before pushing - that leaves work stranded locally
- NEVER say "ready to push when you are" - YOU must push
- If push fails, resolve and retry until it succeeds
<!-- END BEADS INTEGRATION -->
