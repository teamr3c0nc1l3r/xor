---
type: concept
status: draft
created: 2026-05-29
layer: cli
parent: xor-cli
---

# xor-cli: Operation Modes

**Layer:** [[xor-cli]] (CLI Layer)
**Source:** [[pi-feature-spec]] §2 — Operation Modes

Xor runs in one of four modes, selected at startup.

## Mode Matrix

| Mode | Flag | I/O | TUI | Priority |
|------|------|-----|-----|----------|
| Interactive | (default) | TUI | Full | Must-have |
| Print | `-p` | Stdout response | No | Must-have |
| JSON | `--mode json` | JSON lines stdout | No | Should-have |
| RPC | `--mode rpc` | JSONL stdin/stdout | No | Should-have |

## Interactive Mode

The primary mode. Full terminal UI with:

- Startup header (version, loaded files, skills)
- Message display (scrollable conversation)
- Input editor with shortcuts
- Footer (cwd, model, tokens, cost)
- Thinking border indicator

## Print Mode

Non-interactive: prompt → response → exit. Also handles piped stdin.

```bash
xor -p "Summarize this codebase"
cat README.md | xor -p "Summarize this text"
```

## JSON Mode

Outputs all agent events as JSON lines on stdout. No UI. Used for tooling/integration.

```json
{"type":"message_update", "message":{...}, "assistantMessageEvent":{...}}
{"type":"tool_execution_end", "toolCallId":"...", "result":{...}}
{"type":"agent_end", "messages":[...]}
```

## RPC Mode

JSONL protocol over stdin/stdout for embedding in other applications (IDEs, custom UIs).

Commands sent to stdin, responses + events on stdout.

```json
// Send (stdin)
{"id":"req-1", "type":"prompt", "message":"Hello!"}
// Receive (stdout)
{"type":"message_update", ...}
{"id":"req-1", "type":"response", "command":"prompt", "success":true}
```

Supports: prompt, steer, follow_up, abort, set_model, compact, get_state, get_messages, bash, etc.

## SDK Mode

Library embedding via Go API (not a CLI mode per se, but a first-class integration path):

```go
session, _ := xor.CreateSession(cfg)
response, _ := session.Prompt(ctx, "Hello!")
```

## References

- [[pi-feature-spec]] §2
- [[xor-cli-interface]]
- [[xor-profiles]]
- [[xor-ship-system]]
