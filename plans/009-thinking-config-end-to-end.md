# Plan 009: Plumb thinking config end-to-end (Agent → provider → TUI)

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to
> the next step. If anything in the "STOP conditions" section occurs, stop
> and report — do not improvise. When done, update the status row for
> this plan in `plans/README.md` — unless a reviewer dispatched you and
> told you they maintain the index.
>
> **Drift check (run first)**: `git diff --stat e0fa079..HEAD -- xor/xor-agent/types.go xor/xor-agent/agent.go xor/xor-llm/opencodego/ xor/xor-cli/tui/model.go xor/xor-cli/tui/view.go`
> If any in-scope file changed, compare the "Current state" excerpts
> against the live code before proceeding; on a mismatch, treat it as a
> STOP condition.

## Status

- **Priority**: P1
- **Effort**: M
- **Risk**: MED
- **Depends on**: none (can run in parallel with 008 and 010)
- **Category**: feature
- **Planned at**: commit `e0fa079`, 2026-06-17
- **Bead**: `caloric-7w0`

## Why this matters

The thinking display is half-wired today:

- The TUI renders thinking content beautifully (`tui/thinking.go`).
- The bridge forwards `thinking_delta` events (`bridge.go:106-118`).
- The accumulator in the bridge collects them.
- **But the provider (opencodego) never emits `thinking_delta`** because
  the converter (`xor-llm/opencodego/converter.go:46-59` `toChatRequest`)
  does not translate `req.Thinking` to anything the OpenAI Chat API
  understands, and `sseDataToStreamEvent` (lines 269-330) only inspects
  `choice.Delta.Content` — never a thinking/reasoning field.
- The agent never sets `req.Thinking` — `AgentConfig.Thinking` does not
  exist (`xor-agent/types.go:18-31`), and `Prompt`/`PromptStream` build
  the request without consulting a thinking config
  (`agent.go:113-145, 279-309`).
- The TUI's `m.thinking xorllm.ThinkingLevel` field (`tui/model.go:382`)
  is initialized to `xorllm.ThinkingNone` and **never written to**
  anywhere else, so the footer line `"thinking: %s"`
  (`tui/view.go:113-117`) is permanently empty in real use.

This plan closes the loop: plumb the user's chosen thinking level from
the TUI through the agent to the provider so the model actually
receives the request, and the footer's "thinking: …" line lights up.

For opencodego specifically, the OpenAI Chat Completions API does not
have a native "extended thinking" field, but the o-series models accept
a `reasoning_effort: "low" | "medium" | "high"` field. We translate
`ThinkingLevel` to that.

## Current state

`xor/xor-llm/types.go:118-122` — `Request` already has a `Thinking
*ThinkingConfig` field. The provider just ignores it.

`xor/xor-llm/thinking.go:1-90` — `ThinkingLevel`, `ThinkingConfig`,
and budget maps are defined. `NewThinkingConfig(level)` is exported.

`xor/xor-agent/types.go:18-31` — `AgentConfig`:

```go
type AgentConfig struct {
    Provider     xorllm.Provider
    Model        string
    MaxTokens    int
    Tools        []tools.ToolDefinition
    SystemPrompt string
    Verbose      bool
    OnEvent      func(ctx context.Context, event AgentEvent) error
}
```

No `Thinking` field. Default behavior is no thinking.

`xor/xor-agent/agent.go:113-145` (`Prompt`) and `agent.go:279-309`
(`PromptStream`) both build a request with:

```go
req := &xorllm.Request{
    Model:     a.model,
    Messages:  a.messages,
    System:    a.buildSystemPrompt(),
    MaxTokens: a.cfg.MaxTokens,
    // (Stream: true is set only in PromptStream)
}
```

No `req.Thinking = ...` line.

`xor/xor-llm/opencodego/converter.go:46-86` — `toChatRequest` builds
the OpenAI `chatRequest` and never sets `ReasoningEffort` or any
thinking-related field.

`xor/xor-cli/tui/model.go:382, 452, 462` — `m.thinking xorllm.ThinkingLevel`,
initialized to `xorllm.ThinkingNone`, never written. Footer renders
`"thinking: %s"` at `view.go:113-117` if `m.thinking != "" && m.thinking
!= "none"`.

## Commands you will need

| Purpose   | Command                                       | Expected on success |
|-----------|-----------------------------------------------|---------------------|
| Build     | `cd xor && go build ./...`                    | exit 0              |
| Typecheck | `cd xor && go vet ./...`                      | exit 0              |
| Tests     | `cd xor && go test ./xor-agent/... ./xor-llm/... ./xor-cli/tui/...` | all pass            |

## Scope

**In scope** (the only files you should modify):
- `xor/xor-agent/types.go` — add `Thinking` field to `AgentConfig`.
- `xor/xor-agent/agent.go` — set `req.Thinking` in `Prompt` and `PromptStream`.
- `xor/xor-llm/opencodego/converter.go` — translate `req.Thinking` to
  `reasoning_effort` in `toChatRequest`.
- `xor/xor-cli/tui/model.go` — plumb `m.thinking` from `AgentConfig`
  (or accept it as a `RunOptions` field).
- `xor/xor-cli/tui/app.go` — accept the thinking level in `RunOptions`.
- `xor/xor-cli/main.go` — pass the thinking level to `tui.RunOptions`
  (default: read from `cfg.Agent.Thinking` or `ThinkingNone`).

**Out of scope** (do NOT touch):
- `xor/xor-llm/thinking.go` — types are fine as-is.
- `xor/xor-llm/opencodego/provider.go` — provider wiring is fine; the
  converter is the right place for the translation.
- The thinking-budget logic (`GetBudget`, `DefaultBudget` maps) — keep
  the budget ignored at the opencodego layer; it has no equivalent in
  Chat Completions.
- The thinking-block *rendering* in `tui/thinking.go` — that is already
  correct.
- The Ctrl+T keybinding (`update.go:218-222`) — it currently toggles
  the collapse state of rendered thinking blocks. Plan 012 will add
  the *level* cycling on top of this. Do not change Ctrl+T here.

## Git workflow

- Branch: `impl/thinking-config` (or the operator's chosen branch)
- Commit message style:
  `feat(thinking): plumb ThinkingLevel from TUI through Agent to provider`
- Do NOT push or open a PR unless the operator instructed it.

## Steps

### Step 1: Add `Thinking` to `AgentConfig`

In `xor/xor-agent/types.go`, add a `Thinking xorllm.ThinkingLevel` field
to `AgentConfig` (after `MaxTokens`, before `Tools`):

```go
type AgentConfig struct {
    Provider     xorllm.Provider
    Model        string
    MaxTokens    int
    Thinking     xorllm.ThinkingLevel // empty means ThinkingNone
    Tools        []tools.ToolDefinition
    SystemPrompt string
    Verbose      bool
    OnEvent      func(ctx context.Context, event AgentEvent) error
}
```

**Verify**: `cd xor && go build ./...` → exit 0

### Step 2: Set `req.Thinking` in `Prompt` and `PromptStream`

In `xor/xor-agent/agent.go`, in both request-construction blocks
(`agent.go:131-145` for `Prompt`, `agent.go:289-296` for `PromptStream`):

Add immediately after the `MaxTokens` line:

```go
if a.cfg.Thinking != "" && a.cfg.Thinking != xorllm.ThinkingNone {
    req.Thinking = xorllm.NewThinkingConfig(a.cfg.Thinking)
}
```

Use a small helper method `func (a *Agent) thinkingConfig() *xorllm.ThinkingConfig`
to avoid duplication. Define it just below `buildSystemPrompt` (around
`agent.go:355`).

**Verify**: `cd xor && go build ./...` → exit 0

### Step 3: Translate `req.Thinking` → `reasoning_effort` in converter

In `xor/xor-llm/opencodego/converter.go`, add a `ReasoningEffort *string`
field to the `chatRequest` struct (around line 26):

```go
type chatRequest struct {
    Model           string          `json:"model"`
    Messages        []chatMessage   `json:"messages"`
    Temperature     *float64        `json:"temperature,omitempty"`
    TopP            *float64        `json:"top_p,omitempty"`
    MaxTokens       int             `json:"max_tokens,omitempty"`
    Stop            []string        `json:"stop,omitempty"`
    Stream          bool            `json:"stream,omitempty"`
    Tools           []chatTool      `json:"tools,omitempty"`
    ReasoningEffort *string         `json:"reasoning_effort,omitempty"`
}
```

In `toChatRequest` (lines 46-86), after the `Tools` block, add:

```go
if req.Thinking != nil && req.Thinking.Level != "" && req.Thinking.Level != xorllm.ThinkingNone {
    level := string(req.Thinking.Level)
    cReq.ReasoningEffort = &level
}
```

`thinking_low`/`thinking_medium`/`thinking_high` map directly to
OpenAI's `low`/`medium`/`high`. Add a small helper at the top of
`converter.go` for clarity:

```go
// openaiReasoningEffort maps a xorllm.ThinkingLevel to an OpenAI
// Chat Completions reasoning_effort value. Returns nil if the level
// is empty or ThinkingNone (caller should omit the field).
func openaiReasoningEffort(level xorllm.ThinkingLevel) *string {
    if level == "" || level == xorllm.ThinkingNone {
        return nil
    }
    s := string(level) // "low" / "medium" / "high" — already the right values
    return &s
}
```

And use it in `toChatRequest`:

```go
cReq.ReasoningEffort = openaiReasoningEffort(req.Thinking.Level)
```

(Replace the if-block above with this single line; keep the
`if req.Thinking != nil` guard.)

**Verify**: `cd xor && go build ./...` → exit 0

### Step 4: Plumb TUI's `m.thinking` from `RunOptions`

In `xor/xor-cli/tui/app.go`, add a `Thinking xorllm.ThinkingLevel` field
to `RunOptions` (after `ModelName`):

```go
type RunOptions struct {
    Agent      *xoragent.Agent
    ModelName  string
    Thinking   xorllm.ThinkingLevel // empty means ThinkingNone
    CWD        string
    ThemeName  string
    Models     []xorllm.Model
}
```

In `xor/xor-cli/tui/model.go`, add a `thinkingLevel xorllm.ThinkingLevel`
parameter to `NewModel` (or extend it via a `NewModelOption` pattern).
The existing signature is:

```go
func NewModel(agent *xoragent.Agent, modelName, cwd string, models []xorllm.Model) Model
```

Extend it to accept a `thinking xorllm.ThinkingLevel` parameter (after
`models`):

```go
func NewModel(agent *xoragent.Agent, modelName, cwd string, models []xorllm.Model, thinking xorllm.ThinkingLevel) Model
```

Update the body where `m.thinking` is initialized (`model.go:452`) so
it uses the parameter:

```go
m.thinking = thinking
if m.thinking == "" {
    m.thinking = xorllm.ThinkingNone
}
```

Update the call site in `app.go:Run` accordingly.

**Verify**: `cd xor && go build ./...` → exit 0

### Step 5: Pass the thinking level from `main.go`

In `xor/xor-cli/main.go`, in the `case "tui":` block, set
`Thinking: cfg.Agent.Thinking` (or default to `xorllm.ThinkingNone` if
the config field does not exist yet). Then plumb `cfg.Agent.Thinking`
through to `xoragent.AgentConfig.Thinking` so the request actually
carries it.

`xor/xor-cli/config_loader.go` likely defines `AgentConfig` for the
CLI — read it first; if `Thinking` is not a field there, add it. Match
the YAML key `thinking` (string) at the same level as `system_prompt`
and `max_tokens`.

Read `cfg.Agent.Thinking` in the TUI dispatch. If empty, default to
`xorllm.ThinkingNone`.

**Verify**: `cd xor && go build ./...` → exit 0

## Test plan

- New `xor/xor-llm/opencodego/converter_test.go` (or extend if exists)
  with:
  - `TestOpenAIReasoningEffort_Empty` — `nil`.
  - `TestOpenAIReasoningEffort_None` — `nil`.
  - `TestOpenAIReasoningEffort_Low` — `*string("low")`.
  - `TestOpenAIReasoningEffort_Medium` — `*string("medium")`.
  - `TestOpenAIReasoningEffort_High` — `*string("high")`.
  - `TestToChatRequest_IncludesReasoningEffort` — assert the field
    appears in the marshaled JSON when `req.Thinking.Level = "medium"`.
- New `xor/xor-agent/agent_test.go` (or extend) with:
  - `TestAgentConfig_ThinkingPlumbed` — set
    `AgentConfig.Thinking = xorllm.ThinkingMedium` and a mock provider
    that records the request; assert `req.Thinking.Level == "medium"`.
  - `TestAgentConfig_ThinkingNone_Omitted` — `AgentConfig.Thinking = ""`
    or `ThinkingNone`; assert `req.Thinking == nil`.

The mock provider lives at `xor/xor-llm/mock/provider.go` — use it.

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `cd xor && go build ./...` exits 0
- [ ] `cd xor && go vet ./...` exits 0
- [ ] `cd xor && go test ./xor-llm/... ./xor-agent/...` exits 0
- [ ] `grep -n "reasoning_effort" xor/xor-llm/opencodego/converter.go` returns at least 1 match
- [ ] `grep -n "req.Thinking" xor/xor-agent/agent.go` returns at least 2 matches
- [ ] `grep -n "Thinking xorllm.ThinkingLevel" xor/xor-agent/types.go` returns 1 match
- [ ] Footer line "thinking: medium" appears in TUI when
      `cfg.Agent.Thinking = "medium"` (manual smoke test in TUI mode
      with `xor --thinking medium` or equivalent flag).
- [ ] No files outside the in-scope list are modified (`git status`)
- [ ] `plans/README.md` status row updated

## STOP conditions

Stop and report back (do not improvise) if:

- The code at the locations in "Current state" doesn't match the
  excerpts (the codebase has drifted since this plan was written).
- A step's verification fails twice after a reasonable fix attempt.
- The fix appears to require touching an out-of-scope file (e.g., the
  provider's streaming `readSSEStream` is fine; don't touch it).
- You discover the opencodego provider does not support
  `reasoning_effort` for the configured model (the request will fail
  with a 400). Report the model and the error so the operator can
  decide whether to add model-specific capability detection.

## Maintenance notes

- The `openaiReasoningEffort` helper is per-provider. When adding a
  second provider, each one will need its own translation function
  (Anthropic: `thinking: { type: "enabled", budget_tokens: N }`).
- The `Thinking xorllm.ThinkingLevel` field on `AgentConfig` is a
  request-level setting, not a per-message one. If per-message
  overrides are ever needed, move it to `Request.Thinking` (already
  exists) and accept a `Thinking *ThinkingConfig` from the caller.
- The TUI's Ctrl+T collapse toggle is separate from this plan; the
  *level* cycling comes in Plan 012.
