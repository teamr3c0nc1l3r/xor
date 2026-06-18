# Plan 012: Add thinking-level control (Ctrl+Shift+T cycles level)

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to
> the next step. If anything in the "STOP conditions" section occurs, stop
> and report — do not improvise. When done, update the status row for
> this plan in `plans/README.md` — unless a reviewer dispatched you and
> told you they maintain the index.
>
> **Drift check (run first)**: `git diff --stat e0fa079..HEAD -- xor/xor-cli/tui/ xor/xor-agent/agent.go`
> If any in-scope file changed, compare the "Current state" excerpts
> against the live code before proceeding; on a mismatch, treat it as a
> STOP condition.

## Status

- **Priority**: P2
- **Effort**: S
- **Risk**: LOW
- **Depends on**: 009 (thinking config must be plumbed end-to-end)
- **Category**: feature
- **Planned at**: commit `e0fa079`, 2026-06-17
- **Bead**: `caloric-7w0`

## Why this matters

After Plan 009 the agent carries the thinking level through to the
provider, but the user has no way to change it from inside the TUI.
The footer line `"thinking: medium"` (`tui/view.go:113-117`) is
display-only. The user has to quit, edit a config file, and restart
to change the level.

This plan adds a keybinding (`Ctrl+Shift+T`) that cycles through
`none → low → medium → high → none` and immediately updates the
agent's level so the *next* prompt uses it. It also updates the
footer transiently with the new level so the user gets feedback.

## Current state

`xor/xor-cli/tui/model.go:382, 452` — `m.thinking xorllm.ThinkingLevel`
is a model-level field initialized once in `NewModel`.

`xor/xor-cli/tui/model.go:678-685` — `cycleModel()` (Ctrl+P)
demonstrates the pattern: update the model field, push the change to
the agent (`m.agent.SetModel(newModel)`), update the footer, and
invalidate the viewport. We follow the same pattern for thinking.

`xor/xor-cli/tui/update.go:25-37` — `keyMap` defines
`ToggleThinking` (Ctrl+T) and other bindings. `Ctrl+Shift+T` is
unbound.

`xor/xor-agent/agent.go:81-87` — `SetModel` is a method on `Agent`
that takes the lock and updates `a.model`. We will add
`SetThinking` as a sibling.

## Commands you will need

| Purpose   | Command                                       | Expected on success |
|-----------|-----------------------------------------------|---------------------|
| Build     | `cd xor && go build ./...`                    | exit 0              |
| Typecheck | `cd xor && go vet ./...`                      | exit 0              |
| Tests     | `cd xor && go test ./xor-cli/tui/... ./xor-agent/...` | all pass            |

## Scope

**In scope** (the only files you should modify):
- `xor/xor-agent/agent.go` — add `SetThinking(level xorllm.ThinkingLevel)`
  method.
- `xor/xor-cli/tui/update.go` — add `CycleThinking` key binding
  (Ctrl+Shift+T) and a handler that calls the cycle method.
- `xor/xor-cli/tui/model.go` — add `cycleThinking()` method that
  advances `m.thinking`, calls `m.agent.SetThinking(...)`, sets a
  brief status message ("thinking: medium"), and invalidates the
  viewport.

**Out of scope** (do NOT touch):
- The existing `ToggleThinking` binding (Ctrl+T) which toggles
  collapse state. This plan adds a *different* binding.
- The footer rendering — it already shows the level; no change
  needed.
- The `!cmd` / `!!cmd` shell execution.
- A `/thinking` slash command — that can be a follow-up; the
  keybinding is the minimum useful surface.

## Git workflow

- Branch: `feat/thinking-cycle` (or the operator's chosen branch)
- Commit message style:
  `feat(tui): cycle thinking level on Ctrl+Shift+T`
- Do NOT push or open a PR unless the operator instructed it.

## Steps

### Step 1: Add `SetThinking` to `Agent`

In `xor/xor-agent/agent.go`, just below `SetModel` (lines 81-87),
add:

```go
// SetThinking changes the thinking level for subsequent requests.
// Safe for concurrent use.
func (a *Agent) SetThinking(level xorllm.ThinkingLevel) {
    a.mu.Lock()
    defer a.mu.Unlock()
    a.cfg.Thinking = level
}
```

**Verify**: `cd xor && go build ./...` → exit 0

### Step 2: Add the key binding

In `xor/xor-cli/tui/update.go:25-37`, add a new field to `keyMap`:

```go
type keyMap struct {
    ...
    ToggleThinking key.Binding
    ToggleTools   key.Binding
    CycleModel    key.Binding
    CycleThinking key.Binding // NEW
}
```

In `defaultKeyMap()` (lines 40-90), add:

```go
CycleThinking: key.NewBinding(
    key.WithKeys("ctrl+shift+t"),
    key.WithHelp("ctrl+shift+t", "cycle thinking level"),
),
```

Add `CycleThinking` to the `ShortHelp()` and `FullHelp()` slices as
appropriate. (Optional polish: show in welcome screen keybinding
hints.)

**Verify**: `cd xor && go build ./...` → exit 0

### Step 3: Add the cycle handler

In `xor/xor-cli/tui/model.go`, just below `cycleModel` (lines
678-685), add:

```go
// cycleThinking advances the thinking level and pushes the new value
// to the agent. The order is: none → low → medium → high → none.
func (m *Model) cycleThinking() {
    next := map[xorllm.ThinkingLevel]xorllm.ThinkingLevel{
        xorllm.ThinkingNone:   xorllm.ThinkingLow,
        xorllm.ThinkingLow:    xorllm.ThinkingMedium,
        xorllm.ThinkingMedium: xorllm.ThinkingHigh,
        xorllm.ThinkingHigh:   xorllm.ThinkingNone,
        "":                    xorllm.ThinkingLow, // treat empty as none
    }
    m.thinking = next[m.thinking]
    m.agent.SetThinking(m.thinking)
    m.footer.Thinking = string(m.thinking) // updates the footer
}
```

Add a `Thinking string` field to `FooterModel` (`model.go:170-176`)
if it does not already exist — check, and if missing, add it. Then
update the footer in `view.go:113-117` to use `m.footer.Thinking`
instead of `m.thinking` (so the cycle handler can update it
imperatively).

If `m.footer.Thinking` already exists, just write to it.

**Verify**: `cd xor && go build ./...` → exit 0

### Step 4: Wire the key binding in `handleKeyMsg`

In `xor/xor-cli/tui/update.go:handleKeyMsg` (around line 200), add a
case for `CycleThinking`:

```go
case key.Matches(msg, defaultKeyMap().CycleThinking):
    m.cycleThinking()
    m.updateViewport()
    return m, nil
```

Place it next to the existing `ToggleThinking` and `CycleModel`
cases.

**Verify**: `cd xor && go build ./...` → exit 0

### Step 5: Add a status line message (optional polish)

If `m.styles.WarningStyle` and a status-line mechanism already exist
in the model (check `model.go` for any `Status` / `StatusMsg` fields),
write a transient message like `"thinking: medium"` that clears on
the next user input. If no such mechanism exists, skip this step —
the footer update is sufficient feedback.

Do not introduce a new status-line system in this plan; that is a
larger feature (Plan 007 Phase 1 status container). Just rely on the
footer.

**Verify**: `cd xor && go build ./...` → exit 0

## Test plan

- New test in `xor/xor-agent/agent_test.go` (created by Plan 010):
  - `TestAgent_SetThinking` — set to `ThinkingMedium`, then to
    `ThinkingNone`; assert `AgentConfig.Thinking` reflects the change
    (expose `cfg` via a test-only getter, or check the next request
    the agent builds).
- New test in `xor/xor-cli/tui/model_test.go` (file does not exist;
  create it) — package `tui`:
  - `TestCycleThinking_AdvancesLevel` — Model with `m.thinking =
    "none"`; call `cycleThinking`; assert `m.thinking == "low"`.
  - `TestCycleThinking_WrapsAround` — `m.thinking = "high"`; cycle;
    assert `m.thinking == "none"`.
  - `TestCycleThinking_PushesToAgent` — set the agent's level; call
    `cycleThinking`; assert `agent.cfg.Thinking` matches.

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `cd xor && go build ./...` exits 0
- [ ] `cd xor && go vet ./...` exits 0
- [ ] `cd xor && go test ./xor-cli/tui/... ./xor-agent/...` exits 0
- [ ] `grep -n "CycleThinking" xor/xor-cli/tui/update.go` returns at
      least 3 matches (struct field, defaultKeyMap entry, handler case)
- [ ] `grep -n "SetThinking" xor/xor-agent/agent.go` returns at least
      1 match
- [ ] Manual smoke test: in TUI mode with `cfg.Agent.Thinking = "none"`,
      press Ctrl+Shift+T three times; the footer line shows
      `"thinking: high"`, then `"thinking: none"`.
- [ ] No files outside the in-scope list are modified (`git status`)
- [ ] `plans/README.md` status row updated

## STOP conditions

Stop and report back (do not improvise) if:

- The code at the locations in "Current state" doesn't match the
  excerpts (the codebase has drifted since this plan was written).
- A step's verification fails twice after a reasonable fix attempt.
- The fix appears to require touching an out-of-scope file.
- Plan 009 has not landed (the `Thinking` field on `AgentConfig` does
  not exist) — STOP and ask the operator to land Plan 009 first.

## Maintenance notes

- The cycle order (`none → low → medium → high → none`) is a
  placeholder; a future plan can introduce per-model
  `getSupportedThinkingLevels()` (Pi has this in
  `pi-agent-core/dist/types.d.ts:166-169`) and only cycle through
  levels the active model supports.
- A `/thinking <level>` slash command is a natural follow-up; the
  same `cycleThinking` method can be reused with a parsed argument.
- A status-line system for transient messages ("thinking: medium
  (cycling...)") is a separate plan; Plan 007 phase 1.
