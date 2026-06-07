---
type: source
title: "Observation: CLI features implemented: pipe input, @file, JSON/RPC modes, session flags"
slug: obs-2026-06-07-cli-features-implemented-pipe-input-file-json-rpc-modes-sess
status: observation
created: 2026-06-07
updated: 2026-06-07
relevance: high
observed_at: 2026-06-07T18:03:41.941Z
---
# ⭐ Observation: CLI features implemented: pipe input, @file, JSON/RPC modes, session flags
Implemented all 5 missing CLI features for xor-cli:

1. **Pipe input** (main.go): Detects non-terminal stdin via os.Stdin.Stat() & os.ModeCharDevice. Reads piped content and prepends it as context before the prompt. Supports `cat README.md | xor -p "summarize"` pattern.

2. **@file args** (file_args.go): Scans os.Args for `@filename` arguments, reads file contents, prepends with absolute path header. Supports `@filename`, `@./relative/path`, `@/absolute/path`. Errors produce warnings on stderr, skipped files don't abort.

3. **JSON mode** (modes/json.go): `--mode json` flag. Sets agent OnEvent callback that serializes each agent event as a JSON line to stdout. Events: text, tool_use, tool_result, thinking, error, done, usage.

4. **RPC mode** (modes/rpc.go): `--mode rpc` flag. Reads JSONL from stdin, dispatches to methods (prompt, session/create, session/list, shutdown), writes JSONL responses to stdout. Manages sessions internally via map. Handles SIGINT/SIGTERM for graceful shutdown.

5. **Agent event system** (xor-agent/types.go, agent.go): Added AgentEvent/AgentEventType types, OnEvent callback in AgentConfig, SetOnEvent method, and instrumented Prompt() to emit events at each stage (content blocks from responses, tool results, error, usage, done).

Session flags (-c, -r, --session, --fork, --no-session, --list-sessions) were already implemented in flags.go and session_cmds.go before this task. Minor update: flags.go mode help now shows 'json' and 'rpc'.
*Relevance: high*
---
*Observed: 2026-06-07T18:03:41.941Z*