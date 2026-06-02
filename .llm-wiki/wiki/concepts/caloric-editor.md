---
type: concept
status: draft
created: 2026-05-29
layer: cli
parent: caloric-cli
---

# caloric-cli: Input Editor

**Layer:** [[caloric-cli]] (CLI Layer)
**Source:** [[pi-feature-spec]] §15 — Input/Editor

The input editor handles user text entry in interactive mode.

## Features

| Feature | Trigger | Priority |
|---------|---------|----------|
| File reference | Type `@` → fuzzy-search project files | Must-have |
| Path completion | Tab | Must-have |
| Multi-line | Shift+Enter | Must-have |
| Image paste | Ctrl+V (or drag) | Should-have |
| Shell command | `!command` → runs + sends output to LLM | Must-have |
| Hidden shell | `!!command` → runs only, no LLM | Must-have |
| External editor | Ctrl+G opens $EDITOR | Should-have |
| Command prefix | `/` opens slash command autocomplete | Must-have |
| History | Up/Down cycles input history | Should-have |

## Autocomplete

- `@` — file fuzzy-finder (walks project tree)
- `/` — slash commands (built-in + skills + prompt templates)
- Custom providers (extendable)

## Editor State

```go
type Editor struct {
    buffer    []string    // lines
    cursorX   int
    cursorY   int
    scroll    int         // vertical scroll offset
    history   []string    // input history for ↑↓
}
```

## Bash Command Processing

When user types `!command`:
1. Strip the `!` prefix
2. Execute via bash tool (see [[caloric-tool-system]])
3. Capture output + exit code
4. Append result to message context
5. Send to LLM on next prompt

`!!command` does steps 1-3 but skips step 5.

## References

- [[pi-feature-spec]] §15
- [[caloric-cli-modes]]
- [[caloric-tool-system]]
