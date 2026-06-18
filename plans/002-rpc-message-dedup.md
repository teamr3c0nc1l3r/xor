# Plan 002: Fix RPC mode cumulative message duplication

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise.
>
> **Drift check (run first)**: `git diff --stat e0fa079..HEAD -- xor-cli/modes/rpc.go xor-agent/agent.go`
> If either file has changed since this plan was written, compare the
> "Current state" excerpts against the live code before proceeding.

## Status

- **Priority**: P1
- **Effort**: M (a few hours — careful because it touches the session contract)
- **Risk**: MED
- **Depends on**: none
- **Category**: bug (correctness)
- **Planned at**: commit `e0fa079`, 2026-06-16
- **Bead**: `caloric-at4`

## Why this matters

`xor-cli/modes/rpc.go` runs an `rpcState` holding a **single shared
`*xoragent.Agent`** across all RPC calls. On every `prompt` request, the
handler:

1. Loads every message from the session into the agent
2. Runs `agent.Prompt(ctx, message)`
3. Saves **every** agent message back to the session

The agent is never reset. So prompt #2 sees prompt #1's already-persisted
messages plus the originals; prompt #3 sees the doubles of those plus the
originals again. After N prompts the LLM receives ~2^N times the actual
conversation history, wasting context window, increasing latency and cost,
and risking duplicate tool-call re-execution. Sessions also balloon in
storage size.

This breaks every external RPC client (editors, CI integrations) and is the
most insidious bug in the codebase because it only manifests after the
second prompt.

## Current state

`xor-cli/modes/rpc.go` (relevant excerpt — verify lines 89–110 in your tree
for exact positions; `handlePrompt` body is around line 175-225):

```go
// In RunRPC:
state := &rpcState{
    store:    store,
    agent:    agent,                    // ← single shared agent
    sessions: make(map[string]*session.Session),
}

// handlePrompt body (simplified, see file:185-225):
func (s *rpcState) handlePrompt(ctx context.Context, req rpcRequest) {
    // ... params parsing ...

    // Resolve session (auto-create if needed)
    s.mu.Lock()
    sess, exists := s.sessions[params.SessionID]
    // ...
    s.mu.Unlock()

    // Load existing session messages into the agent.
    if sess != nil {
        for _, m := range sess.Messages() {
            s.agent.AppendMessages(m)   // ← APPENDS, never resets
        }
    }

    // Run the prompt.
    result, err := s.agent.Prompt(ctx, params.Message)
    if err != nil { ... }

    // Persist new messages to the session.
    s.mu.Lock()
    for _, m := range s.agent.Messages() {  // ← saves EVERYTHING
        e := session.MessageEntry(sess.LeafID, m)
        sess.AppendEntry(e)
    }
    if err := s.store.Save(ctx, sess); err != nil { ... }
    s.mu.Unlock()
    // ...
}
```

The `xoragent.Agent` type lives in `xor-agent/agent.go`. Look for an
existing `Reset()` method on `*Agent` (the audit suggested one may exist);
if it does, use it. If not, you may need to add a minimal one — see Step 2.

The `AppendMessages(m)` API appends a single message; `AppendMessages(...)`
(variadic) appends many. There is no documented `SetMessages` or `Clear`.

## Commands you will need

| Purpose   | Command                                                | Expected on success |
|-----------|--------------------------------------------------------|---------------------|
| Build     | `cd xor && go build ./...`                             | exit 0               |
| Test      | `cd xor && go test ./xor-cli/... ./xor-agent/...`      | all pass             |
| Vet       | `cd xor && go vet ./...`                               | exit 0               |
| Manual RPC | `cd xor && go run ./xor-cli -m rpc` then `printf '%s\n' '{"jsonrpc":"2.0","id":"1","method":"session/create","params":{"cwd":"/tmp"}}' '{"jsonrpc":"2.0","id":"2","method":"prompt","params":{"session_id":"...","message":"hi"}}' '{"jsonrpc":"2.0","id":"3","method":"prompt","params":{"session_id":"...","message":"again"}}' | only 2 new user/assistant pairs in session JSONL after 2 prompts |

## Scope

**In scope**:

- `xor-cli/modes/rpc.go` — fix `handlePrompt` to not duplicate
- `xor-agent/agent.go` — add `Reset()` method to `*Agent` if not present
- `xor-agent/agent_test.go` (create) — add a test for `Reset()`

**Out of scope** (do NOT touch):

- `xor-cli/tui/...` — the TUI manages its own agent lifecycle per session
- `xor-agent/session/...` — session storage itself is correct; the bug is
  in the *RPC handler's* use of the session messages
- The agent's tool loop, message types, or event emission
- Any change to the public RPC protocol or response shape

## Git workflow

- Branch: `fix/rpc-message-dedup`
- One commit: `fix(rpc): reset agent between prompts to prevent message duplication`
- Do NOT push or open a PR unless the operator instructed it

## Steps

### Step 1: Inspect the `xoragent.Agent` type for an existing Reset/SetMessages/Clear method

Run `grep -nE 'func \(a \*Agent\) (Reset|Clear|SetMessages|TruncateMessages)' xor-agent/agent.go`.

- If `Reset()` exists: skip to Step 3
- If only `Reset()` on a sub-component exists, you may need to add a thin
  wrapper that calls the existing reset AND clears the agent's `messages`
  slice — see Step 2

**Verify**: grep output recorded; the absence/presence of `Reset()` is known

### Step 2 (only if Step 1 found no Reset): add a Reset method to *Agent

In `xor-agent/agent.go`, add:

```go
// Reset clears the agent's in-memory message history, token counters, and any
// per-session state. The agent retains its configuration (Provider, Tools,
// Model, SystemPrompt, etc.) and can be reused for a new conversation.
func (a *Agent) Reset() {
    a.mu.Lock()
    defer a.mu.Unlock()
    a.messages = nil
    // Reset any other per-session state tracked on the Agent struct
    // (e.g., usage counters, tool-call dedup set, streaming buffers).
    // Inspect the Agent struct fields and reset each to its zero value.
}
```

Read the `Agent` struct in full first to identify all per-session fields.
Add to existing tests in `xor-agent/agent_test.go` (create if absent) a
test that:

1. Creates an agent
2. Appends a message
3. Calls `Reset()`
4. Asserts `agent.Messages()` is empty
5. Asserts the agent can still `Prompt()` (config retained)

**Verify**: `cd xor && go test ./xor-agent/ -run TestAgentReset -v` → PASS

### Step 3: Fix handlePrompt in rpc.go

In `xor-cli/modes/rpc.go`, modify `handlePrompt` so the agent is reset
before loading session messages. The minimal change:

```go
// BEFORE loading messages:
s.agent.Reset()   // ← add this line

// Existing loop stays the same:
if sess != nil {
    for _, m := range sess.Messages() {
        s.agent.AppendMessages(m)
    }
}
```

Keep the rest of `handlePrompt` unchanged. The save-back path (which
writes all agent messages) is now correct because the agent only contains
the freshly-loaded session messages plus the new prompt's response.

**Verify**: `cd xor && go build ./...` → exit 0

### Step 4: Add a regression test

In `xor-cli/modes/` create `rpc_test.go` (if not present). The test must:

1. Spin up an `rpcState` with a mock `Agent` (use `xoragent.NewAgent` with
   the `mock` provider from `xor-llm/mock/`)
2. Send 2 prompt requests with the same session ID
3. Assert the saved session contains exactly:
   - The user message from prompt #1
   - The assistant response to prompt #1
   - The user message from prompt #2
   - The assistant response to prompt #2
4. Assert NO duplicates (no message ID or content appears twice)

Use the same JSON-RPC framing as the production code path
(`writeRPCResult` / `writeRPCError` are package-private — call `handleRPC`
directly with a constructed `rpcRequest`).

**Verify**: `cd xor && go test ./xor-cli/modes/ -v -run TestRPCNoDuplication` → PASS

### Step 5: Run the full test suite

**Verify**: `cd xor && go test ./...` → all pass, no regressions

### Step 6: Commit

Stage `xor-cli/modes/rpc.go`, `xor-agent/agent.go` (if changed), and
`xor-agent/agent_test.go` and/or `xor-cli/modes/rpc_test.go` (if created).

**Verify**: `git show HEAD --stat` → at most 4 files, no out-of-scope changes

## Test plan

- New: `xor-agent/agent_test.go` — `TestAgentReset` (only if Step 2 ran)
- New: `xor-cli/modes/rpc_test.go` — `TestRPCNoDuplication`
- Existing: `go test ./...` — no regressions

## Done criteria

- [ ] `cd xor && go build ./...` exits 0
- [ ] `cd xor && go vet ./...` exits 0
- [ ] `cd xor && go test ./...` exits 0
- [ ] `grep -n 's.agent.Reset()' xor-cli/modes/rpc.go` returns 1 hit
- [ ] `TestRPCNoDuplication` passes; covers 2-prompt regression
- [ ] No files outside Scope list are modified
- [ ] Bead `caloric-at4` closed at session end

## STOP conditions

- The `Agent` struct holds state you cannot safely reset (e.g., goroutines
  with no clean shutdown). STOP and report — this may need a redesign where
  each RPC prompt creates a fresh `Agent` instead of resetting a shared one.
- The save-back path (`s.store.Save(ctx, sess)`) produces different entries
  on disk after the fix than the existing on-disk format and the test
  fixtures rely on the old format. STOP and discuss migration with operator.
- The `Agent.Messages()` accessor returns a slice that aliases the agent's
  internal slice (so `Reset()` would corrupt the loaded messages). Read the
  accessor carefully; if it returns the internal slice, copy it before reset.

## Maintenance notes

- The fix assumes the agent is **stateless between sessions** (configuration
  is set once at startup; only messages and per-session state vary). If
  future features make the agent session-stateful (e.g., a persistent tool
  registry), the `Reset()` method must be revisited
- TUI mode creates a fresh agent per session already (`xor-cli/main.go`
  constructs `xoragent.NewAgent` once, but TUI uses session commands that
  load+reset similarly) — verify TUI is not affected by reading
  `handleSessionCommands` in `xor-cli/session_cmds.go`
