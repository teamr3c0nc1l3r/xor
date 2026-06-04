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
