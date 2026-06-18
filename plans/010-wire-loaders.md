# Plan 010: Wire skills/extensions/prompts/context loaders into Agent + main.go

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to
> the next step. If anything in the "STOP conditions" section occurs, stop
> and report — do not improvise. When done, update the status row for
> this plan in `plans/README.md` — unless a reviewer dispatched you and
> told you they maintain the index.
>
> **Drift check (run first)**: `git diff --stat e0fa079..HEAD -- xor/xor-agent/agent.go xor/xor-agent/types.go xor/xor-cli/main.go`
> If any in-scope file changed, compare the "Current state" excerpts
> against the live code before proceeding; on a mismatch, treat it as a
> STOP condition.

## Status

- **Priority**: P1
- **Effort**: M
- **Risk**: MED
- **Depends on**: none (Plan 011 depends on this)
- **Category**: feature
- **Planned at**: commit `e0fa079`, 2026-06-17
- **Bead**: `caloric-ie4`

## Why this matters

Four packages — `xor-agent/skills`, `xor-agent/extension`,
`xor-agent/prompts`, `xor-agent/context` — are fully implemented with
unit tests but **zero production callers**. `grep -rn "earendil-works/xor/xor-agent/(skills|extension|prompts|context)" xor/xor-cli/ xor/xor-agent/agent.go` returns zero matches (only the
loaders' own packages import them).

`xor/xor-agent/agent.go:351-365` — `buildSystemPrompt` is plain: it
appends the default prompt and tool list, nothing else. No skill
descriptions, no `AGENTS.md`/`CLAUDE.md` context, no prompt templates,
no extensions.

This plan wires them up. The result: a user with `AGENTS.md` in their
project gets that file's contents in the system prompt; skills
declared in `~/.agents/skills/<name>/SKILL.md` become available;
extensions under `~/.xor/extensions/` get loaded; and the agent
knows about all of it.

Plan 011 (display loaded resources at startup) depends on this plan
to have the loaders return their discovered lists.

## Current state

`xor/xor-agent/skills/loader.go` — `SkillLoader` with `DiscoverSkills()`
returning `[]Skill`. Exposes `InjectDescriptions(skills []Skill) string`
at lines 152-164 (the obvious system-prompt integration point —
currently never called).

`xor/xor-agent/extension/manager.go` — `ExtensionManager` with
`StartAll(ctx)`, `Shutdown()`, `Reload()`. `discovery.go` provides
`ExtensionDiscovery`. The manager is **never instantiated** in
production code.

`xor/xor-agent/prompts/loader.go` — `PromptLoader` with
`DiscoverTemplates()` returning `[]Template`. `Expand` does positional
`$1`, `$2`, `$@` substitution. Never used by production code.

`xor/xor-agent/context/context_file.go` — `ContextFileLoader` with
`Discover(cwd string) []ContextFile`. Has helpers `SystemContent`,
`AppendContent`, `InfoContent` for assembling the final injected
content. Never used by production code.

`xor/xor-agent/agent.go:32-46` — `Agent` struct:

```go
type Agent struct {
    provider xorllm.Provider
    model    string
    cfg      AgentConfig

    messages []xorllm.Message
    state    AgentState
    registry *tools.ToolRegistry

    mu sync.Mutex
}
```

No `*skills.SkillLoader`, no `*context.ContextFileLoader`, no
`*prompts.PromptLoader`, no `*extension.ExtensionManager`.

`xor/xor-agent/agent.go:351-365` — `buildSystemPrompt`:

```go
func (a *Agent) buildSystemPrompt() string {
    prompt := a.defaultSystemPrompt()
    if a.registry != nil && a.registry.Size() > 0 {
        prompt += "\n\nYou have access to the following tools:\n"
        for _, td := range a.registry.List() {
            prompt += fmt.Sprintf("- %s: %s\n", td.Name, td.Description)
        }
    }
    return prompt
}
```

`xor/xor-cli/main.go:188-194` — default tools:

```go
defaultTools := []tools.ToolDefinition{
    tools.ReadTool(),
    tools.BashTool(),
    tools.GrepTool(),
}
```

(The four missing tools — `EditTool`, `WriteTool`, `FindTool`, `LsTool`
— are tracked by plan `001-register-missing-tools.md`; do not add
them here.)

## Commands you will need

| Purpose   | Command                                       | Expected on success |
|-----------|-----------------------------------------------|---------------------|
| Build     | `cd xor && go build ./...`                    | exit 0              |
| Typecheck | `cd xor && go vet ./...`                      | exit 0              |
| Tests     | `cd xor && go test ./xor-agent/...`           | all pass            |

## Scope

**In scope** (the only files you should modify):
- `xor/xor-agent/types.go` — add loader fields to `AgentConfig`.
- `xor/xor-agent/agent.go` — add loader fields to `Agent`, use them in
  `buildSystemPrompt` and `buildMessages` (system-prompt only; do not
  change tool-execution logic).
- `xor/xor-cli/main.go` — instantiate the loaders and pass them via
  `AgentConfig`.

**Out of scope** (do NOT touch):
- The four loader packages themselves (`xor-agent/skills`,
  `xor-agent/extension`, `xor-agent/prompts`, `xor-agent/context`) —
  they are complete and tested.
- The `xor-agent/tools` registry — do not register extension tools in
  this plan (that's a separate concern; `extension/watcher.go` and
  the `ExtensionManager.ExecuteTool` API need a follow-up).
- The TUI's `RunOptions` and `tui.Run` — Plan 011 handles surfacing
  the loaded resources. This plan just makes them discoverable.
- The session store — loaders do not need session awareness for
  prompt construction.

## Git workflow

- Branch: `impl/wire-loaders` (or the operator's chosen branch)
- Commit message style:
  `feat(agent): wire skills/extensions/prompts/context loaders into system prompt`
- Do NOT push or open a PR unless the operator instructed it.

## Steps

### Step 1: Add loader fields to `AgentConfig`

In `xor/xor-agent/types.go`, add four optional fields to `AgentConfig`:

```go
type AgentConfig struct {
    Provider     xorllm.Provider
    Model        string
    MaxTokens    int
    Thinking     xorllm.ThinkingLevel
    Tools        []tools.ToolDefinition
    SystemPrompt string
    Verbose      bool
    OnEvent      func(ctx context.Context, event AgentEvent) error

    // Optional loaders. When set, their discovered content is
    // injected into the system prompt at buildSystemPrompt time.
    Skills   *skills.SkillLoader
    Context  *context.ContextFileLoader
    Prompts  *prompts.PromptLoader
    // Extensions are loaded separately by the CLI; Agent does not
    // own the ExtensionManager lifecycle in this plan.
}
```

Add the imports at the top of `types.go`:

```go
import (
    "context"

    xorllm "github.com/earendil-works/xor/xor-llm"
    "github.com/earendil-works/xor/xor-agent/context"
    "github.com/earendil-works/xor/xor-agent/prompts"
    "github.com/earendil-works/xor/xor-agent/skills"
    "github.com/earendil-works/xor/xor-agent/tools"
)
```

(Adjust the existing import block — keep `context` if already
imported; merge the new ones.)

**Verify**: `cd xor && go build ./...` → exit 0

### Step 2: Add loader fields to `Agent` struct and constructor

In `xor/xor-agent/agent.go`, add three fields to `Agent` (mirror the
`AgentConfig` fields; `ExtensionManager` is not stored on the agent
in this plan):

```go
type Agent struct {
    provider xorllm.Provider
    model    string
    cfg      AgentConfig

    messages []xorllm.Message
    state    AgentState
    registry *tools.ToolRegistry

    // Discovered resource caches (populated lazily on first
    // buildSystemPrompt call; read-only after that).
    skillList   []skills.Skill
    contextList []context.ContextFile
    promptList  []prompts.Template

    mu sync.Mutex
}
```

Add the imports if not present.

In `NewAgent` (lines 53-65), after `registry`, populate the fields:

```go
return &Agent{
    provider: config.Provider,
    model:    config.Model,
    cfg:      config,
    registry: registry,
    state:    StateIdle,
}
```

becomes:

```go
a := &Agent{
    provider: config.Provider,
    model:    config.Model,
    cfg:      config,
    registry: registry,
    state:    StateIdle,
}
return a
```

(no change to field initialization — the cached lists are populated
in `buildSystemPrompt`).

**Verify**: `cd xor && go build ./...` → exit 0

### Step 3: Inject loader content in `buildSystemPrompt`

Replace `xor/xor-agent/agent.go:351-365` `buildSystemPrompt` with:

```go
func (a *Agent) buildSystemPrompt() string {
    a.mu.Lock()
    defer a.mu.Unlock()
    prompt := a.defaultSystemPrompt()

    // 1. Context files (AGENTS.md, CLAUDE.md, etc.) — info block.
    if a.cfg.Context != nil {
        a.contextList = a.cfg.Context.Discover(a.cwdForDiscovery())
        if info := a.cfg.Context.InfoContent(a.contextList); info != "" {
            prompt += "\n\n" + info
        }
    }

    // 2. Skill descriptions.
    if a.cfg.Skills != nil {
        a.skillList = a.cfg.Skills.DiscoverSkills()
        if inj := a.cfg.Skills.InjectDescriptions(a.skillList); inj != "" {
            prompt += "\n\n" + inj
        }
    }

    // 3. Prompt templates (no expansion here — they are exposed for
    //    slash commands and TUI display; not auto-injected).
    if a.cfg.Prompts != nil {
        a.promptList = a.cfg.Prompts.DiscoverTemplates()
    }

    // 4. Tool list.
    if a.registry != nil && a.registry.Size() > 0 {
        prompt += "\n\nYou have access to the following tools:\n"
        for _, td := range a.registry.List() {
            prompt += fmt.Sprintf("- %s: %s\n", td.Name, td.Description)
        }
    }
    return prompt
}

// cwdForDiscovery returns the working directory for context-file
// discovery. Defaults to "." when unset.
func (a *Agent) cwdForDiscovery() string {
    if a.cfg.SystemPrompt != "" {
        // Reuse the system prompt's "Current working directory" line
        // if a future change threads cwd through. For now default.
        _ = a.cfg.SystemPrompt
    }
    return "."
}
```

(The `cwdForDiscovery` helper is a placeholder; see the note in step 5
about the cwd injection — Plan 011 adds the cwd to the TUI welcome
screen, and the agent will pick it up via a follow-up. The default
`"."` is safe — it walks from the process CWD.)

Note on lock order: the existing `Prompt` and `PromptStream` already
acquire `a.mu` before calling `buildSystemPrompt` indirectly. Since
`buildSystemPrompt` is unexported and only called from those methods,
the lock is fine. Verify by reading the call sites — if `buildSystemPrompt`
is called anywhere *without* the lock held, add a separate method
`buildSystemPromptLocked()` and rename the public one to a wrapper
that takes the lock.

**Verify**: `cd xor && go build ./...` → exit 0

### Step 4: Expose the discovered lists via accessors

Add three methods on `*Agent` (just below `Messages`):

```go
// LoadedSkills returns a copy of the discovered skills.
func (a *Agent) LoadedSkills() []skills.Skill { ... }

// LoadedContextFiles returns a copy of the discovered context files.
func (a *Agent) LoadedContextFiles() []context.ContextFile { ... }

// LoadedPromptTemplates returns a copy of the discovered prompt templates.
func (a *Agent) LoadedPromptTemplates() []prompts.Template { ... }
```

Each takes the lock, returns a defensive copy. Plan 011 consumes these.

**Verify**: `cd xor && go build ./...` → exit 0

### Step 5: Instantiate loaders in `main.go`

In `xor/xor-cli/main.go`, in the agent construction block (around
line 195-205):

```go
agent := xoragent.NewAgent(xoragent.AgentConfig{
    Provider:     provider,
    Model:        model,
    MaxTokens:    agentMaxTokens,
    Tools:        defaultTools,
    SystemPrompt: cfg.Agent.SystemPrompt,
    Verbose:      cfg.Verbose,
})
```

extend it to:

```go
// Discover resources (lazily — discovery runs on first prompt).
skillLoader := skills.NewSkillLoader()
ctxFileLoader := context.NewContextFileLoader()
promptLoader := prompts.NewPromptLoader()

agent := xoragent.NewAgent(xoragent.AgentConfig{
    Provider:     provider,
    Model:        model,
    MaxTokens:    agentMaxTokens,
    Tools:        defaultTools,
    SystemPrompt: cfg.Agent.SystemPrompt,
    Verbose:      cfg.Verbose,
    Skills:       skillLoader,
    Context:      ctxFileLoader,
    Prompts:      promptLoader,
})
```

Add the imports:

```go
import (
    ...
    "github.com/earendil-works/xor/xor-agent/context"
    "github.com/earendil-works/xor/xor-agent/prompts"
    "github.com/earendil-works/xor/xor-agent/skills"
)
```

(Adjust to match the existing import style.)

**Verify**: `cd xor && go build ./...` → exit 0

## Test plan

- New test in `xor/xor-agent/agent_test.go` (file does not exist;
  create it) — package `xoragent`:
  - `TestBuildSystemPrompt_InjectsSkillDescriptions` — set
    `cfg.Skills` to a loader with a stub skill directory; call
    `buildSystemPrompt` indirectly via `agent.Prompt` with a mock
    provider; assert the prompt contains the skill name.
  - `TestBuildSystemPrompt_InjectsContextInfo` — set `cfg.Context`
    with a stub `AGENTS.md`; assert the prompt contains the file's
    content.
  - `TestLoadedSkills_AfterPrompt` — after one `Prompt` call, the
    `LoadedSkills()` slice is populated.
  - `TestBuildSystemPrompt_NoLoaders` — empty `AgentConfig.Skills`
    etc. does not panic and returns a valid prompt (regression test
    for the default-cfg path).

The `mock` provider (`xor/xor-llm/mock/provider.go`) is suitable; use
it to record the request and assert on `req.System`.

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `cd xor && go build ./...` exits 0
- [ ] `cd xor && go vet ./...` exits 0
- [ ] `cd xor && go test ./xor-agent/...` exits 0; new tests pass
- [ ] `grep -rn "earendil-works/xor/xor-agent/skills\"" xor/xor-cli/`
      returns at least 1 match
- [ ] `grep -rn "earendil-works/xor/xor-agent/context\"" xor/xor-cli/`
      returns at least 1 match
- [ ] `grep -rn "earendil-works/xor/xor-agent/prompts\"" xor/xor-cli/`
      returns at least 1 match
- [ ] `agent.LoadedSkills()` returns a non-nil (possibly empty) slice
      after one `Prompt` call
- [ ] No files outside the in-scope list are modified (`git status`)
- [ ] `plans/README.md` status row updated

## STOP conditions

Stop and report back (do not improvise) if:

- The code at the locations in "Current state" doesn't match the
  excerpts (the codebase has drifted since this plan was written).
- A step's verification fails twice after a reasonable fix attempt.
- The fix appears to require touching an out-of-scope file (in
  particular, do not modify the four loader packages — they are
  frozen for this plan).
- A loader's public API does not match what this plan assumes
  (e.g., `Discover` returns a different shape). Read the package's
  tests to confirm the API; if it has changed, STOP and report the
  drift.

## Maintenance notes

- The discovered lists are cached on the `Agent` after the first
  `buildSystemPrompt` call. If a user's environment changes (they add
  a skill, edit `AGENTS.md`) mid-session, the changes will not show
  up until the agent is recreated. A future plan can add a `Reload`
  method.
- `ExtensionManager` is intentionally not wired on the Agent in this
  plan. The `xor-agent/extension` package is more complex (subprocess
  lifecycle, tool registration, file watcher); wiring it requires
  a follow-up plan that is a sibling of 001-register-missing-tools.
- `cwdForDiscovery` defaults to `"."` — the agent process's CWD.
  This is fine for the default case (user runs `xor` from the
  project root). A follow-up can thread an explicit `cwd` through
  `AgentConfig`.
