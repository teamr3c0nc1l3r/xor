# xor TUI — Interactive Multi-Turn Test Plan

## Setup

- [ ] Binary built: `go build -o xor ./xor-cli` in `xor/`
- [ ] Config healthy: `~/.xor/config.yaml` has API key
- [ ] tmux available: `which tmux`
- [ ] Working window clean: no stale `xor-test` window

---

## TC01 — Basic Prompt (Smoke)

Verify the TUI starts, accepts a prompt, and returns a response.

| # | Step | Command | Expected | Result |
|---|------|---------|----------|--------|
| 1 | Launch TUI in tmux | `tmux new-window -d -n "xor-test" -c /home/k/Git/Personal/caloric/xor; sleep 1; tmux send-keys -t "xor-test" "./xor" Enter; sleep 2` | Welcome screen with "xor coding agent" |  |
| 2 | Send a simple prompt | `tmux send-keys -t "xor-test" "What is 2+2? Reply with just the number." Enter` | Prompt submitted |  |
| 3 | Wait for response | `sleep 15` | — |  |
| 4 | Capture and inspect response | `tmux capture-pane -t "xor-test" -p -S -40` | Assistant text contains "4" |  |
| 5 | Verify thinking indicator gone | `tmux capture-pane -t "xor-test" -p -S -5 \| grep -c "xor is thinking"` | Output `0` (not still thinking) |  |
| 6 | Verify no errors | `tmux capture-pane -t "xor-test" -p -S -40 \| grep -c "Error:"` | Output `0` (no errors) |  |

**TC01 verdict:**  PASS / FAIL / BLOCKED

---

## TC02 — Multi-Turn Follow-Up

Verify conversation context is preserved across turns.

| # | Step | Command | Expected | Result |
|---|------|---------|----------|--------|
| 1 | Send follow-up | `tmux send-keys -t "xor-test" "Now multiply that result by 5 and reply with just the number." Enter` | Prompt submitted |  |
| 2 | Wait for response | `sleep 15` | — |  |
| 3 | Capture response | `tmux capture-pane -t "xor-test" -p -S -40` | Assistant text contains "20" |  |
| 4 | Verify user entry visible | grep for "multiply that result" | Present in conversation |  |
| 5 | No errors | grep "Error:" | 0 matches |  |
| 6 | No stuck thinking | grep "xor is thinking" on last 5 lines | 0 matches |  |

**TC02 verdict:**  PASS / FAIL / BLOCKED

---

## TC03 — Shell Command (`!`)

Verify the `!command` feature executes bash and shows output in a tool box.

| # | Step | Command | Expected | Result |
|---|------|---------|----------|--------|
| 1 | Send shell command | `tmux send-keys -t "xor-test" '!echo "hello xor test"' Enter` | Shell executes |  |
| 2 | Wait | `sleep 8` | — |  |
| 3 | Capture output | `tmux capture-pane -t "xor-test" -p -S -30` | Tool box with "hello xor test" |  |
| 4 | No thinking stuck | grep "xor is thinking" on last 5 lines | 0 matches |  |
| 5 | No errors | grep "Error:" | 0 matches |  |

**TC03 verdict:**  PASS / FAIL / BLOCKED

---

## TC04 — Abort During Streaming

Verify Escape aborts the stream cleanly, no error entry appears, editor is usable.

| # | Step | Command | Expected | Result |
|---|------|---------|----------|--------|
| 1 | Send a long prompt | `tmux send-keys -t "xor-test" "Write a detailed essay about Go error handling" Enter` | Stream starts |  |
| 2 | Verify streaming | `sleep 3; tmux capture-pane -t "xor-test" -p -S -5 \| grep -c "xor is thinking"` | Output `1` (is thinking) |  |
| 3 | Abort with Escape | `tmux send-keys -t "xor-test" Escape` | Stream aborts |  |
| 4 | Wait for cleanup | `sleep 4` | — |  |
| 5 | Verify thinking indicator gone | `tmux capture-pane -t "xor-test" -p -S -5 \| grep -c "xor is thinking"` | Output `0` |  |
| 6 | Verify NO "context canceled" error in conversation | `tmux capture-pane -t "xor-test" -p -S -30 \| grep -c "context canceled"` | Output `0` |  |
| 7 | Send a follow-up to prove editor works | `tmux send-keys -t "xor-test" "What is the capital of France? Reply with just the city name." Enter; sleep 15` | New response appears |  |
| 8 | Capture follow-up | `tmux capture-pane -t "xor-test" -p -S -25` | Contains "Paris" |  |

**TC04 verdict:**  PASS / FAIL / BLOCKED

---

## TC05 — Multi-Turn Conversation with Context

Verify the agent remembers context across multiple turns.

| # | Step | Command | Expected | Result |
|---|------|---------|----------|--------|
| 1 | Start fresh session | New tmux window, launch xor | Welcome screen |  |
| 2 | Turn 1: Ask about Go testing | Send "List 3 Go testing libraries and briefly describe each" | Response lists 3 libraries |  |
| 3 | Wait | sleep 20 | — |  |
| 4 | Verify thinking done | grep 0 matches of "xor is thinking" | Clean |  |
| 5 | Turn 2: Ask follow-up about one | Send "Which of those is best for testing TUI applications and why?" | Response references libraries from turn 1 |  |
| 6 | Wait | sleep 20 | — |  |
| 7 | Turn 3: Ask in context | Send "Write a minimal test for a Bubble Tea model using that library" | Shows actual code |  |
| 8 | Wait | sleep 25 | — |  |
| 9 | Verify all 3 turns visible | grep for entries from each turn | All present |  |
| 10 | No errors across any turn | grep "Error:" | 0 matches |  |

**TC05 verdict:**  PASS / FAIL / BLOCKED

---

## TC06 — Quit (Ctrl+C twice)

| # | Step | Command | Expected | Result |
|---|------|---------|----------|--------|
| 1 | Press Ctrl+C once | `tmux send-keys -t "xor-test" C-c; sleep 1` | Warning message appears |  |
| 2 | Press Ctrl+C again | `tmux send-keys -t "xor-test" C-c; sleep 2` | TUI exits |  |
| 3 | Capture post-exit | `tmux capture-pane -t "xor-test" -p -S -5` | Shell prompt visible |  |
| 4 | Cleanup window | `tmux kill-window -t "xor-test" 2>/dev/null` | Window gone |  |

**TC06 verdict:**  PASS / FAIL / BLOCKED

---

## Summary

| Test | Status |
|------|--------|
| TC01 — Basic Prompt | ✅ PASS |
| TC02 — Multi-Turn Follow-Up | ✅ PASS |
| TC03 — Shell Command (`!`) | ✅ PASS |
| TC04 — Abort During Streaming | ✅ PASS |
| TC05 — Multi-Turn Conversation with Context | ✅ PASS |
| TC06 — Quit (Ctrl+C twice) | ✅ PASS |

**All tests:** ✅ **PASS**

## Bugs Found & Fixed

### 1. Stream never signals completion (bridge → TUI hang)
- **Root cause:** The bridge used `for event := range eventCh` to consume SSE events.
  When the `readSSEStream` goroutine returned (after `[DONE]`), the event channel was closed,
  the range loop exited, and `StreamMsg{Type: "done"}` was sent. This worked in standalone
  testing but the TUI never received the "done" message in practice.
- **Fix:** Rewrote the bridge event loop to use a `select` with an explicit close check
  (`ok` from channel receive). Added a 30-second response timeout that fires if the
  stream doesn't complete after receiving the first text delta.
- **Files:** `xor/xor-cli/tui/bridge.go`

### 2. Footer "thinking..." persists as terminal artifact
- **Root cause:** When the mode transitions from `ModeStreaming` to `ModeInput`, the footer
  becomes shorter (no " ⣾ xor is thinking..." text). The terminal does not clear the
  remaining characters on the line, so the previous frame's text lingered on screen.
- **Fix:** Added `lipgloss.Width()`-based padding to `renderFooter()` so the footer string
  always fills the terminal width, overwriting any residual characters.
- **Files:** `xor/xor-cli/tui/view.go`

### 3. Abort adds unwanted "context canceled" error entry
- **Root cause:** `abortCurrentStream()` closed the abort channel, which cancelled the
  bridge context. The SSE reader got "context canceled" and sent an error event through
  the bridge, which surfaced as a conversation error entry.
- **Fix:** Added `streamAborted` flag to the Model. `abortCurrentStream()` sets it.
  `handleStreamError()` and `handleStreamDone()` check it and silently return if the
  stream was intentionally aborted.
- **Files:** `xor/xor-cli/tui/model.go`, `xor/xor-cli/tui/update.go`
