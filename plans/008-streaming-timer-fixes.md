# Plan 008: Fix streaming timer bugs in bridge.go

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to
> the next step. If anything in the "STOP conditions" section occurs, stop
> and report — do not improvise. When done, update the status row for
> this plan in `plans/README.md` — unless a reviewer dispatched you and
> told you they maintain the index.
>
> **Drift check (run first)**: `git diff --stat e0fa079..HEAD -- xor/xor-cli/tui/bridge.go`
> If `bridge.go` changed since this plan was written, compare the
> "Current state" excerpts against the live code before proceeding; on a
> mismatch, treat it as a STOP condition.

## Status

- **Priority**: P1
- **Effort**: S
- **Risk**: LOW
- **Depends on**: none
- **Category**: bug
- **Planned at**: commit `e0fa079`, 2026-06-17
- **Bead**: `caloric-ie4`

## Why this matters

The streaming bridge has two real bugs in its timeout handling that
cause spurious "stream timed out" errors during normal operation. The
`responseTimer.Reset()` is called *without first draining* the timer
channel, which under Go's timer semantics means a stale value can fire
on the next read. The 30 s post-first-delta timer is also too aggressive
— long thinking pauses or large tool-call argument chunks can leave the
stream silent for >30 s without being unhealthy.

The 120 s `maxSilent` arm is the right ceiling. Fix the drain and
remove the 30 s arm.

## Current state

`xor/xor-cli/tui/bridge.go` — the streaming bridge that drains the
provider's event channel and forwards events to the TUI update loop.

Key section (`bridge.go:96-127`):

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
        case <-responseTimer.C:
            msg := "stream did not complete"
            if gotFirstDelta {
                msg = fmt.Sprintf("stream timed out %.0fs after first text", responseTimeout.Seconds())
            }
            out <- StreamMsg{Type: "error", Error: fmt.Errorf(msg)}
            return

        case event, ok := <-eventCh:
            ...
            if !gotFirstDelta && event.Type != "done" && event.Type != "error" {
                gotFirstDelta = true
                responseTimer.Reset(responseTimeout)
            }

            switch event.Type {
            case "content_block_delta":
                if gotFirstDelta {
                    responseTimer.Reset(responseTimeout)  // ← no drain
                }
                ...
```

Two bugs:

1. **`responseTimer.Reset(30s)` is wrong as a post-first-delta timeout**
   — replace with a no-op. The 120 s `maxSilent` arm at the top of the
   `for` loop is the only real "stream is dead" signal we need. Resetting
   to 30 s on every text delta means a 31 s thinking pause is fatal.

2. **`responseTimer.Reset()` is called without draining** the channel.
   Go's `Timer.Reset` documentation explicitly warns: *"Reset should
   always be invoked on stopped or expired timers with drained
   channels."* After 120 s of streaming, the timer will have fired and
   been read, but if the model emits a delta within the same loop
   iteration, the race can leave a stale token in the channel that
   fires as a false-positive timeout.

The two-arm design (one `maxSilent` timer that is *not* reset on
deltas, plus the case for handling its expiry) is the correct pattern.

## Commands you will need

| Purpose   | Command                                | Expected on success |
|-----------|----------------------------------------|---------------------|
| Build     | `cd xor && go build ./...`             | exit 0              |
| Typecheck | `cd xor && go vet ./...`               | exit 0              |
| Tests     | `cd xor && go test ./xor-cli/tui/...`  | all pass            |

The repo builds with `go build ./...` from the `xor/` module root (the
`go.mod` is at `xor/go.mod`).

## Scope

**In scope** (the only files you should modify):
- `xor/xor-cli/tui/bridge.go`

**Out of scope** (do NOT touch):
- The 120 s `maxSilent` arm — it is correct, keep it.
- Any other timeout in the bridge (the agent goroutine itself is
  guarded by `ctx`).
- The TUI model's `ModeStreaming` logic in `xor/xor-cli/tui/update.go`.

## Git workflow

- Branch: `fix/streaming-timer-drain` (or whatever the operator says)
- Commit message style: `fix(bridge): drain timer channel before reset,
  remove aggressive 30s post-delta timeout`
- Do NOT push or open a PR unless the operator instructed it.

## Steps

### Step 1: Remove the 30s post-delta reset

In `xor/xor-cli/tui/bridge.go`:

- Delete the `if gotFirstDelta { responseTimer.Reset(responseTimeout) }`
  block inside `case "content_block_delta":` (lines 117-119).
- Delete the `responseTimeout` constant declaration.
- Update the "stream timed out 30s after first text" error message to
  use `maxSilent` instead, e.g. `fmt.Sprintf("stream did not produce
  events for %.0fs", maxSilent.Seconds())`.
- Simplify the `case <-responseTimer.C:` arm to a single message: the
  stream produced no events for `maxSilent` (no more `gotFirstDelta`
  branching needed — we only ever set the timer to `maxSilent`).

The whole inner block should look roughly like:

```go
const maxSilent = 120 * time.Second
responseTimer := time.NewTimer(maxSilent)
defer responseTimer.Stop()

streamDone := false
for !streamDone {
    select {
    case <-responseTimer.C:
        out <- StreamMsg{
            Type:  "error",
            Error: fmt.Errorf("stream did not produce events for %.0fs", maxSilent.Seconds()),
        }
        return

    case event, ok := <-eventCh:
        if !ok {
            streamDone = true
            continue
        }
        // (gotFirstDelta tracking is no longer needed)
        ...
```

**Verify**: `cd xor && go build ./...` → exit 0

### Step 2: Add a regression test for the drain pattern

Create `xor/xor-cli/tui/bridge_test.go` (file does not exist; the
package has zero tests today). Add a test that:

1. Creates a `time.NewTimer(2 * time.Millisecond)`.
2. Waits 10 ms (timer fires and channel has 1 token).
3. Calls `drainTimer(t)` (new helper you add) and asserts `len(t.C) == 0`.
4. Calls `t.Reset(2 * time.Millisecond)` — the next 10 ms wait should
   produce exactly one fire (not a stale one).

Place the `drainTimer` helper at the top of `bridge.go`:

```go
// drainTimer consumes any pending value from a Timer's channel so
// the next Reset() does not race with a stale token.
func drainTimer(t *time.Timer) {
    if !t.Stop() {
        select {
        case <-t.C:
        default:
        }
    }
}
```

The test file should follow the same package (`package tui`) and use
`testing` and `time` from the standard library. Aim for a single
`TestDrainTimer` and a `TestResetAfterDrain` table test.

**Verify**: `cd xor && go test ./xor-cli/tui/ -run TestDrain -v` → all
pass.

### Step 3: Wire drainTimer into any future Reset call

Confirm there are no other `Reset` calls on the timer in `bridge.go`
that need draining. The current code only resets in two places
(content_block_delta and the gotFirstDelta path) — both of which are
removed in step 1, so the new code does not call Reset at all. Add a
comment above `time.NewTimer` saying: "Single-use timer; if Reset is
ever added back, wrap in drainTimer()."

**Verify**: `cd xor && go vet ./...` → exit 0

## Test plan

- New `xor/xor-cli/tui/bridge_test.go` with:
  - `TestDrainTimer` — drain consumes a fired timer.
  - `TestResetAfterDrain` — Reset on a drained timer fires only once.
- Existing tests must continue to pass: `cd xor && go test ./...` exits 0.

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `cd xor && go build ./...` exits 0
- [ ] `cd xor && go vet ./...` exits 0
- [ ] `cd xor && go test ./xor-cli/tui/...` exits 0; new tests pass
- [ ] `grep -n "responseTimeout" xor/xor-cli/tui/bridge.go` returns 0 matches
- [ ] `grep -n "responseTimer.Reset" xor/xor-cli/tui/bridge.go` returns 0 matches
- [ ] No files outside the in-scope list are modified (`git status`)
- [ ] `plans/README.md` status row updated

## STOP conditions

Stop and report back (do not improvise) if:

- The code at the locations in "Current state" doesn't match the
  excerpts (the codebase has drifted since this plan was written).
- A step's verification fails twice after a reasonable fix attempt.
- The fix appears to require touching an out-of-scope file.

## Maintenance notes

- The `drainTimer` helper is reusable — if any future timer in the
  TUI/bridge needs `Reset`, follow the same pattern.
- The 120 s `maxSilent` ceiling is a coarse sanity check. If users
  routinely hit it, the right fix is to add a keepalive / "still
  alive" event type from the provider, not to raise the ceiling.
