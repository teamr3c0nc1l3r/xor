---
type: concept
status: draft
created: 2026-05-29
layer: cli
parent: caloric-cli
---

# caloric-cli: CLI Interface

**Layer:** [[caloric-cli]] (CLI Layer)
**Source:** [[pi-feature-spec]] §3 — CLI Interface

The command-line interface: flags, arguments, env vars, and file arguments.

## Usage

```bash
caloric [options] [@files...] [messages...]
```

## Flags

| Flag | Description |
|------|-------------|
| `-p` | Print mode (non-interactive) |
| `--mode` | Mode: json, rpc |
| `--provider` | Provider name |
| `--model` | Model pattern or ID |
| `--thinking` | Thinking level |
| `--tools` | Tool allowlist |
| `-c` | Continue most recent session |
| `-r` | Resume / browse sessions |
| `--session` | Specific session path/ID |
| `--fork` | Fork specific session |
| `--no-session` | Ephemeral mode |
| `--no-context-files` | Skip AGENTS.md |
| `--verbose` | Verbose startup |
| `-v` | Version |
| `-h` | Help |

## File Arguments

Prefix files with `@` to include in the message:

```bash
caloric @prompt.md "Answer this"
caloric -p @screenshot.png "What's in this image?"
```

## Pipe Input

```bash
cat README.md | caloric -p "Summarize this text"
```

## Environment Variables

| Variable | Purpose |
|----------|---------|
| `ANTHROPIC_API_KEY` | Anthropic API key |
| `OPENAI_API_KEY` | OpenAI API key |
| `CALORIC_CONFIG_DIR` | Override config directory |
| `CALORIC_SESSION_DIR` | Override session directory |
| `CALORIC_OFFLINE` | Disable network operations |

## Flag Parsing

```go
type CLIFlags struct {
    PrintMode        bool
    JSONMode         bool
    RPCMode          bool
    Provider         string
    Model            string
    Thinking         string
    Tools            []string
    Continue         bool
    Resume           bool
    Session          string
    Fork             string
    NoSession        bool
    NoContextFiles   bool
    Verbose          bool
    Version          bool
    Help             bool
    Files            []string  // @file arguments
    Messages         []string  // positional arguments
}

func ParseFlags(args []string) (*CLIFlags, error)
```

## References

- [[pi-feature-spec]] §3
- [[caloric-cli-modes]]
- [[caloric-configuration]]
