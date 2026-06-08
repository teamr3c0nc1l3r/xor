# xor.tmux-test — Interactive TUI Testing via Tmux

**For AI agent use.** This skill describes how to test the xor TUI
interactively — the agent runs each command one at a time, inspects
output, and marks results in a checklist.

## Prerequisites

```bash
which tmux
tmux -V
```

Binary must be built:
```bash
cd /home/k/Git/Personal/caloric/xor && go build -o xor ./xor-cli
```

Config at `~/.xor/config.yaml` must have a valid API key.

## Window Lifecycle

### Create a test window (detached, never steals focus)

```bash
tmux new-window -d -n "xor-test" -c /home/k/Git/Personal/caloric/xor
```

### Clean up

```bash
tmux kill-window -t "xor-test" 2>/dev/null
```

## Sending Keys

| Action | Command |
|--------|---------|
| Launch TUI | `tmux send-keys -t "xor-test" "./xor" Enter; sleep 2` |
| Text prompt | `tmux send-keys -t "xor-test" "your prompt here" Enter` |
| Escape (abort) | `tmux send-keys -t "xor-test" Escape` |
| Ctrl+C (quit) | `tmux send-keys -t "xor-test" C-c` |

## Capturing Output

```bash
# Last 40 lines of the pane
tmux capture-pane -t "xor-test" -p -S -40

# Scrollback + visible
tmux capture-pane -t "xor-test" -p -S -
```

## Assertions (run after capture)

```bash
# Check thinking indicator
tmux capture-pane -t "xor-test" -p -S -5 | grep -c "xor is thinking"
# 0 = not thinking, 1 = still thinking

# Check for errors
tmux capture-pane -t "xor-test" -p -S -40 | grep -c "Error:"
# 0 = no errors

# Check for specific text in response
tmux capture-pane -t "xor-test" -p -S -40 | grep -c "Paris"
# >0 = text found

# Check welcome screen
tmux capture-pane -t "xor-test" -p -S -30 | head -5
```

## Workflow Pattern

For each test case in the plan:

1. **Prepare** — Create window or ensure clean slate
2. **Send** — Send keys to the TUI
3. **Wait** — Use `sleep N` for response time
4. **Capture** — Snapshot the pane
5. **Assert** — Run grep/count checks
6. **Record** — Mark PASS/FAIL in the test plan checklist
7. **Clean** — Quit TUI and/or kill window before next test

## Timing Guide

| Scenario | Wait Time |
|----------|-----------|
| TUI init (welcome screen) | `sleep 2` |
| Short prompt response | `sleep 15` |
| Long prompt / essay | `sleep 25` |
| Abort propagation | `sleep 4` |
| Shell command | `sleep 8` |
| Quit (two Ctrl+C) | `sleep 3` total |

## Gotchas

- `capture-pane -p` includes ANSI escape sequences. Grep works on the
  visible text but the output looks messy when printed directly. Use
  `grep -c` for counts instead of visual inspection when possible.
- The thinking indicator `⣾ xor is thinking...` appears in the footer
  (last 5 lines) during streaming and disappears on `ModeInput`.
- After abort, a stale error `StreamMsg` from the bridge may still arrive.
  The `streamAborted` flag suppresses it. If `Error: stream closed
  unexpectedly` appears, the bridge finished without sending an error —
  this means the abort worked (the channel closed cleanly).
- If the TUI won't start, check `~/.xor/config.yaml` syntax.
