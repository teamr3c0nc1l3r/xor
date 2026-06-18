# Plan 003: Fix Timer.Reset stale channel in TUI stream bridge

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise.
>
> **Drift check (run first)**: `git diff --stat e0fa079..HEAD -- xor-cli/tui/bridge.go`
> If `xor-cli/tui/bridge.go` has changed since this plan was written, compare
> the "Current state" excerpts against the live code before proceeding.

## Status

- **Priority**: P1
- **Effort**: S (≤ 1 hour)
- **Risk**: LOW
- **Depends on**: none
- **Category**: bug (correctness)
- **Planned at**: commit `e0fa079`, 2026-06-16
- **Bead**: `caloric-dho`

## Why this matters

`xor-cli/tui/bridge.go` runs a select loop that watches both a stream
event channel and a `responseTimer` (used to detect "stream went silent
for too long"). On every `content_block_delta` event the code calls
`responseTimer.Reset(responseTimeout)`.

**The Go bug**: per the `time.Timer` docs, calling `Reset(d)` on a timer
whose channel has not been drained causes a stale value to remain in the
channel buffer if the timer had already fired. The next `select` receive
on `<-responseTimer.C` then returns immediately, **falsely firing the
timeout error path** even though the stream is healthy.

The result: during long LLM generations (slow models, large contexts),
the user sees intermittent "stream timed out" errors and the agent
aborts, even though the stream is producing deltas correctly. This is
the textbook Go timer pitfall — one line of missing drain code.

## Current state

`xor-cli/tui/bridge.go` (the function is a stream handler, name likely
`streamBridge` or similar — verify the function signature in your tree):

```go
const (
    responseTimeout = 30 * time.Second
    maxSilent       = 120 * time.Second
)
responseTimer := time.NewTimer(maxSilent)
defer responseTimer.Stop()
gotFirstDelta := false

var textBuilder strings.Builder
var toolCalls []ToolBox
streamDone := false

for !streamDone {
    select {
    case <-responseTimer.C:                    // ← can fire spuriously
        msg := "stream did not complete"
        if gotFirstDelta {
            msg = fmt.Sprintf("stream timed out %.0fs after first text",
                responseTimeout.Seconds())
        }
        out <- StreamMsg{Type: "error", Error: fmt.Errorf(msg)}
        return

    case event, ok := <-eventCh:
        if !ok { streamDone = true; continue }

        if !gotFirstDelta && event.Type != "done" && event.Type != "error" {
            gotFirstDelta = true
            responseTimer.Reset(responseTimeout)   // ← first reset, no drain
        }

        switch event.Type {
        case "content_block_delta":
            if gotFirstDelta {
                responseTimer.Reset(responseTimeout)  // ← BUG: no drain
            }
            // ... append to textBuilder, send StreamMsg{Type: "delta"} ...
        // ...
        }
    }
}
```

The fix is the canonical drain-before-Reset idiom:

```go
if !responseTimer.Stop() {
    select {
    case <-responseTimer.C:
    default:
    }
}
responseTimer.Reset(responseTimeout)
```

Apply this at every `Reset` call site (there are two: the first-delta
branch and the per-delta branch).

## Commands you will need

| Purpose   | Command                                | Expected on success |
|-----------|----------------------------------------|---------------------|
| Build     | `cd xor && go build ./...`             | exit 0               |
| Test      | `cd xor && go test ./xor-cli/tui/...`  | all pass             |
| Vet       | `cd xor && go vet ./...`               | exit 0               |
| Race      | `cd xor && go test -race ./xor-cli/tui/...` | no data races   |

## Scope

**In scope**:

- `xor-cli/tui/bridge.go` — add drain-before-Reset at both call sites

**Out of scope**:

- Other timer usage in the TUI (e.g., the spinner — it's separate)
- The `responseTimeout` / `maxSilent` constants (don't tune yet)
- The stream event handling logic (the bug is purely in the timer reset)

## Git workflow

- Branch: `fix/timer-reset-drain`
- One commit: `fix(tui): drain responseTimer channel before Reset to prevent false stream timeouts`
- Do NOT push or open a PR

## Steps

### Step 1: Add a helper function

Near the top of `xor-cli/tui/bridge.go` (or in a new `xor-cli/tui/timer.go`
if the codebase has a "small file" convention — see `xor-agent/context/`
for the pattern), add:

```go
// resetTimer drains any pending fire on t.C and then resets t to fire
// after d. This is the canonical pattern from the time.Timer docs.
//
// Required because Reset on a timer whose channel has not been drained
// leaves a stale value in the channel; the next select receive would
// return immediately, falsely triggering the timeout path.
func resetTimer(t *time.Timer, d time.Duration) {
    if !t.Stop() {
        select {
        case <-t.C:
        default:
        }
    }
    t.Reset(d)
}
```

**Verify**: `cd xor && go build ./...` → exit 0 (function compiles)

### Step 2: Replace both Reset call sites

In the stream bridge, replace each `responseTimer.Reset(responseTimeout)`
with `resetTimer(responseTimer, responseTimeout)`. There are exactly
two call sites (first-delta branch and per-delta branch). Do not change
any other behavior.

**Verify**: `grep -n 'responseTimer.Reset' xor-cli/tui/bridge.go` → 0 hits

### Step 3: Add a regression test

Create or extend `xor-cli/tui/bridge_test.go`. Use `time.NewTimer` and a
mock channel to verify:

1. Start with timer already expired
2. Call `resetTimer(t, large)` WITHOUT first draining
3. Assert `<-t.C` does NOT return immediately (proves the fix)

Test sketch:

```go
func TestResetTimerDoesNotLeakStaleFire(t *testing.T) {
    tmr := time.NewTimer(10 * time.Millisecond)
    time.Sleep(20 * time.Millisecond)  // let it fire
    // The channel has a stale value
    select {
    case <-tmr.C:  // consumes the stale value
    default:
    }

    resetTimer(tmr, time.Hour)

    // After reset, channel should be empty until the new duration
    select {
    case <-tmr.C:
        t.Fatal("resetTimer did not drain stale fire")
    case <-time.After(50 * time.Millisecond):
        // good
    }
}
```

**Verify**: `cd xor && go test ./xor-cli/tui/ -run TestResetTimer -v` → PASS

### Step 4: Run the full test suite with race detector

**Verify**: `cd xor && go test -race ./xor-cli/...` → all pass

### Step 5: Commit

Stage only `xor-cli/tui/bridge.go` and the new/updated test file.

**Verify**: `git show HEAD --stat` → exactly 1 or 2 files changed

## Test plan

- New: `xor-cli/tui/bridge_test.go` — `TestResetTimerDoesNotLeakStaleFire`
- Existing: `go test -race ./xor-cli/...` — no regressions

## Done criteria

- [ ] `cd xor && go build ./...` exits 0
- [ ] `cd xor && go vet ./...` exits 0
- [ ] `cd xor && go test -race ./xor-cli/...` exits 0
- [ ] `grep -n 'responseTimer.Reset' xor-cli/tui/bridge.go` returns 0 hits
- [ ] `grep -n 'resetTimer' xor-cli/tui/bridge.go` returns ≥ 2 hits (call sites)
- [ ] `TestResetTimerDoesNotLeakStaleFire` passes
- [ ] No files outside Scope list are modified
- [ ] Bead `caloric-dho` closed at session end

## STOP conditions

- The bridge function uses a different timer setup than the excerpt shows
  (e.g., a single `Reset` at the end of the loop, or no timer at all)
- The codebase already has a `resetTimer` helper (use the existing one
  instead of adding a new one)
- Adding the drain introduces a deadlock (e.g., the select case ordering
  must be re-examined)

## Maintenance notes

- The pattern applies anywhere a `time.Timer` is `Reset` from a `select`
  on its channel. If other timer resets exist in the codebase, audit them
  with the same pattern. (Quick check: `grep -rn '\.Reset(' xor-cli/`)
- A more robust long-term fix is to use `time.AfterFunc` or a ticker with
  explicit cancellation, but that's a larger refactor — out of scope here
