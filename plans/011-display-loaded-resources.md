# Plan 011: Display loaded resources on startup (welcome screen)

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to
> the next step. If anything in the "STOP conditions" section occurs, stop
> and report — do not improvise. When done, update the status row for
> this plan in `plans/README.md` — unless a reviewer dispatched you and
> told you they maintain the index.
>
> **Drift check (run first)**: `git diff --stat e0fa079..HEAD -- xor/xor-cli/tui/ xor/xor-cli/main.go`
> If any in-scope file changed, compare the "Current state" excerpts
> against the live code before proceeding; on a mismatch, treat it as a
> STOP condition.

## Status

- **Priority**: P1
- **Effort**: M
- **Risk**: LOW
- **Depends on**: 010 (loaders must be wired first so the lists exist)
- **Category**: feature
- **Planned at**: commit `e0fa079`, 2026-06-17
- **Bead**: `caloric-ie4`

## Why this matters

The TUI's welcome screen today is a hard-coded 7-line string
(`xor/xor-cli/tui/view.go:62-91` `renderWelcome`) with the same
generic hints regardless of environment. The user sees no indication
of:

- Which `AGENTS.md` (or `CLAUDE.md`) was loaded into the system prompt
- Which skills were discovered
- Which prompt templates are available
- Which extensions (when wired) are running

Pi's startup shows a `[Context]`, `[Skills]`, `[Prompts]`, `[Extensions]`,
`[Themes]` panel grouped by scope. We will do a simpler version: a
single panel on the welcome screen listing each loaded resource by
name (and path for context files), with a "Loaded N skills, M
templates, K context files" summary if the lists are long.

## Current state

`xor/xor-cli/tui/view.go:62-91` — `renderWelcome`:

```go
func (m Model) renderWelcome() string {
    var b strings.Builder

    welcomeStyle := lipgloss.NewStyle().
        Width(m.viewport.Width).
        Height(m.viewport.Height).
        Align(lipgloss.Center, lipgloss.Center)

    version := "xor v0.1.0"
    if m.modelName != "" {
        version += " — " + m.modelName
    }

    content := fmt.Sprintf(
        "%s\n\n%s\n\n%s\n%s\n%s\n%s\n%s\n%s\n%s",
        m.styles.AssistantLabel.Render("xor coding agent"),
        m.styles.MutedStyle.Render(version),
        m.styles.MutedStyle.Render("Type a message and press Enter to start."),
        m.styles.MutedStyle.Render("Ctrl+C twice to quit. Esc to cancel."),
        m.styles.MutedStyle.Render("Shift+Enter for multiline."),
        m.styles.MutedStyle.Render("↑↓ for history, PgUp/PgDn to scroll."),
        m.styles.MutedStyle.Render("!command runs cmd, feeds to LLM; !! just shows output."),
        m.styles.MutedStyle.Render("Ctrl+T toggles thinking; Ctrl+O toggles tool boxes."),
        m.styles.MutedStyle.Render("Ctrl+P cycles through available models."),
    )
    b.WriteString(welcomeStyle.Render(content))
    return b.String()
}
```

`xor/xor-cli/tui/app.go:18-30` — `RunOptions`:

```go
type RunOptions struct {
    Agent     *xoragent.Agent
    ModelName string
    CWD       string
    ThemeName string
    Models    []xorllm.Model
}
```

No fields for the loaded-resource lists. The TUI has no way to ask the
agent what it discovered.

`xor/xor-cli/tui/model.go:80-200` — `Model` struct. No fields for
loaded skills / context / prompts.

## Commands you will need

| Purpose   | Command                                       | Expected on success |
|-----------|-----------------------------------------------|---------------------|
| Build     | `cd xor && go build ./...`                    | exit 0              |
| Typecheck | `cd xor && go vet ./...`                      | exit 0              |
| Tests     | `cd xor && go test ./xor-cli/tui/...`         | all pass            |

## Scope

**In scope** (the only files you should modify):
- `xor/xor-cli/tui/app.go` — add `LoadedSkills`, `LoadedContextFiles`,
  `LoadedPromptTemplates` fields to `RunOptions`.
- `xor/xor-cli/tui/model.go` — add corresponding fields to `Model`;
  accept them in `NewModel`; expose a `LoadedResources()` method or
  store them.
- `xor/xor-cli/tui/view.go` — replace `renderWelcome` to render the
  resource panel.
- `xor/xor-cli/main.go` — populate the `RunOptions` fields from
  `agent.LoadedSkills()`, `agent.LoadedContextFiles()`,
  `agent.LoadedPromptTemplates()`.

**Out of scope** (do NOT touch):
- The `Model` welcome-screen styling and keybinding hint lines
  (keep them; render *above* the resource panel).
- The four loader packages — they are frozen (per Plan 010).
- The other TUI components (editor, viewport, footer) — no changes
  needed for this plan.

## Git workflow

- Branch: `feat/tui-welcome-resources` (or the operator's chosen
  branch; this plan sits on top of Plan 010's branch if executed
  sequentially)
- Commit message style:
  `feat(tui): show loaded skills/context/prompts on welcome screen`
- Do NOT push or open a PR unless the operator instructed it.

## Steps

### Step 1: Extend `RunOptions`

In `xor/xor-cli/tui/app.go`, add three fields:

```go
type RunOptions struct {
    Agent                  *xoragent.Agent
    ModelName              string
    Thinking               xorllm.ThinkingLevel
    CWD                    string
    ThemeName              string
    Models                 []xorllm.Model
    LoadedSkills           []skills.Skill
    LoadedContextFiles     []context.ContextFile
    LoadedPromptTemplates  []prompts.Template
}
```

Add imports:

```go
import (
    ...
    xorllm "github.com/earendil-works/xor/xor-llm"
    "github.com/earendil-works/xor/xor-agent/context"
    "github.com/earendil-works/xor/xor-agent/prompts"
    "github.com/earendil-works/xor/xor-agent/skills"
)
```

(Match existing import grouping style — three groups, stdlib,
third-party, local.)

**Verify**: `cd xor && go build ./...` → exit 0

### Step 2: Extend `Model` and `NewModel`

In `xor/xor-cli/tui/model.go`, add three slice fields to `Model`
(next to `modelName`, `cwd`):

```go
loadedSkills          []skills.Skill
loadedContextFiles    []context.ContextFile
loadedPromptTemplates []prompts.Template
```

Extend the `NewModel` signature. The current signature
(`model.go:392`):

```go
func NewModel(agent *xoragent.Agent, modelName, cwd string, models []xorllm.Model, thinking xorllm.ThinkingLevel) Model
```

becomes:

```go
func NewModel(
    agent *xoragent.Agent,
    modelName, cwd string,
    models []xorllm.Model,
    thinking xorllm.ThinkingLevel,
    loadedSkills []skills.Skill,
    loadedContextFiles []context.ContextFile,
    loadedPromptTemplates []prompts.Template,
) Model
```

In the `NewModel` body, populate the new fields:

```go
m.loadedSkills = loadedSkills
m.loadedContextFiles = loadedContextFiles
m.loadedPromptTemplates = loadedPromptTemplates
```

Add the imports for `skills`, `context`, `prompts` at the top of
`model.go`.

**Verify**: `cd xor && go build ./...` → exit 0

### Step 3: Update `app.go:Run` to pass the lists

In `xor/xor-cli/tui/app.go:Run`, update the `NewModel` call:

```go
m := NewModel(
    opts.Agent, opts.ModelName, opts.CWD, opts.Models,
    opts.Thinking,
    opts.LoadedSkills, opts.LoadedContextFiles, opts.LoadedPromptTemplates,
)
```

**Verify**: `cd xor && go build ./...` → exit 0

### Step 4: Render the resource panel in `renderWelcome`

In `xor/xor-cli/tui/view.go`, replace `renderWelcome` (lines 62-91)
with a version that renders the existing welcome + a new
`renderLoadedResources` block below the keybinding hints.

The shape of the new section (one line per category, or "Loaded N
items" when the list is long):

```
[Context]
  AGENTS.md (cwd)

[Skills]
  my-skill, another-skill, … (3)

[Prompts]
  review, refactor (2)
```

If a category is empty, omit the heading.

Add a new function:

```go
func (m Model) renderLoadedResources() string {
    var b strings.Builder
    labelStyle := m.styles.MutedStyle
    itemStyle := m.styles.Base

    if len(m.loadedContextFiles) > 0 {
        b.WriteString(labelStyle.Render("[Context]") + "\n")
        for _, f := range m.loadedContextFiles {
            b.WriteString(itemStyle.Render("  " + filepath.Base(f.Path)) + "\n")
        }
    }
    if len(m.loadedSkills) > 0 {
        b.WriteString(labelStyle.Render("[Skills]") + "\n")
        names := make([]string, 0, len(m.loadedSkills))
        for _, s := range m.loadedSkills {
            names = append(names, s.Name)
        }
        if len(names) <= 6 {
            b.WriteString(itemStyle.Render("  " + strings.Join(names, ", ")) + "\n")
        } else {
            b.WriteString(itemStyle.Render(fmt.Sprintf("  %s, … (%d)",
                strings.Join(names[:6], ", "), len(names))) + "\n")
        }
    }
    if len(m.loadedPromptTemplates) > 0 {
        b.WriteString(labelStyle.Render("[Prompts]") + "\n")
        names := make([]string, 0, len(m.loadedPromptTemplates))
        for _, p := range m.loadedPromptTemplates {
            names = append(names, p.Name)
        }
        b.WriteString(itemStyle.Render("  " + strings.Join(names, ", ")) + "\n")
    }
    return b.String()
}
```

Update `renderWelcome` to call it below the existing keybinding
hints:

```go
func (m Model) renderWelcome() string {
    var b strings.Builder
    welcomeStyle := lipgloss.NewStyle().
        Width(m.viewport.Width).
        Height(m.viewport.Height).
        Align(lipgloss.Center, lipgloss.Center)

    version := "xor v0.1.0"
    if m.modelName != "" {
        version += " — " + m.modelName
    }

    var content strings.Builder
    content.WriteString(m.styles.AssistantLabel.Render("xor coding agent") + "\n\n")
    content.WriteString(m.styles.MutedStyle.Render(version) + "\n\n")
    content.WriteString(m.styles.MutedStyle.Render("Type a message and press Enter to start.") + "\n")
    content.WriteString(m.styles.MutedStyle.Render("Ctrl+C twice to quit. Esc to cancel.") + "\n")
    content.WriteString(m.styles.MutedStyle.Render("Shift+Enter for multiline.") + "\n")
    content.WriteString(m.styles.MutedStyle.Render("↑↓ for history, PgUp/PgDn to scroll.") + "\n")
    content.WriteString(m.styles.MutedStyle.Render("!command runs cmd, feeds to LLM; !! just shows output.") + "\n")
    content.WriteString(m.styles.MutedStyle.Render("Ctrl+T toggles thinking; Ctrl+O toggles tool boxes.") + "\n")
    content.WriteString(m.styles.MutedStyle.Render("Ctrl+P cycles through available models.") + "\n")

    resources := m.renderLoadedResources()
    if resources != "" {
        content.WriteString("\n" + resources)
    }

    b.WriteString(welcomeStyle.Render(content.String()))
    return b.String()
}
```

Add `"path/filepath"` to the import list of `view.go` if it is not
already imported.

**Verify**: `cd xor && go build ./...` → exit 0

### Step 5: Populate the `RunOptions` lists from `main.go`

In `xor/xor-cli/main.go`, in the `case "tui":` block (around line
220-230), populate the new `RunOptions` fields:

```go
err := tui.Run(tui.RunOptions{
    Agent:                agent,
    ModelName:            model,
    Thinking:             cfg.Agent.Thinking,
    CWD:                  cwd,
    ThemeName:            flags.Theme,
    Models:               availableModels,
    LoadedSkills:         agent.LoadedSkills(),
    LoadedContextFiles:   agent.LoadedContextFiles(),
    LoadedPromptTemplates: agent.LoadedPromptTemplates(),
})
```

Note: `LoadedSkills()` etc. return empty slices until the agent's
first prompt runs (per Plan 010's caching). To populate the welcome
screen with the *real* lists at startup, call
`agent.Prompt(ctx, "")` with a no-op prompt or expose a
`RefreshResources()` method. The simplest path: add a helper on
`Agent` that runs the discovery synchronously without sending a
prompt. Add to `Agent`:

```go
// RefreshDiscoveries runs the configured loaders and caches the
// results. Safe to call before any Prompt call. Idempotent.
func (a *Agent) RefreshDiscoveries() {
    a.mu.Lock()
    defer a.mu.Unlock()
    if a.cfg.Skills != nil {
        a.skillList = a.cfg.Skills.DiscoverSkills()
    }
    if a.cfg.Context != nil {
        a.contextList = a.cfg.Context.Discover(".")
    }
    if a.cfg.Prompts != nil {
        a.promptList = a.cfg.Prompts.DiscoverTemplates()
    }
}
```

Call `agent.RefreshDiscoveries()` immediately after `NewAgent(...)`
in `main.go` (before the `case "tui":` block). The call to
`buildSystemPrompt` will then hit the cache on the first prompt.

**Verify**: `cd xor && go build ./...` → exit 0

## Test plan

- New test in `xor/xor-cli/tui/view_test.go` (file does not exist;
  create it) — package `tui`:
  - `TestRenderLoadedResources_Empty` — all three lists empty;
    returns `""`.
  - `TestRenderLoadedResources_OneSkill` — `LoadedSkills = [{Name:
    "foo"}]`; the rendered string contains `"[Skills]"` and `"foo"`.
  - `TestRenderLoadedResources_Truncation` — 10 skills; only 6 names
    appear and the trailing `"(10)"` is present.
  - `TestRenderWelcome_IncludesResources` — Model with 1 skill;
    `renderWelcome` output contains `"[Skills]"` and the skill name.
- The `RefreshDiscoveries` test goes in `xor/xor-agent/agent_test.go`
  (Plan 010 created that file):
  - `TestRefreshDiscoveries_PopulatesCaches` — construct an agent
    with stub loaders; call `RefreshDiscoveries`; assert
    `LoadedSkills()` returns the stub.

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `cd xor && go build ./...` exits 0
- [ ] `cd xor && go vet ./...` exits 0
- [ ] `cd xor && go test ./xor-cli/tui/... ./xor-agent/...` exits 0
- [ ] `grep -n "renderLoadedResources" xor/xor-cli/tui/view.go`
      returns at least 1 match
- [ ] `grep -n "RefreshDiscoveries" xor/xor-agent/agent.go` returns
      at least 1 match
- [ ] Manual smoke test: with one `AGENTS.md` in `cwd` and one skill
      in `~/.agents/skills/foo/`, the TUI welcome screen shows
      `[Context]` and `[Skills]` sections.
- [ ] No files outside the in-scope list are modified (`git status`)
- [ ] `plans/README.md` status row updated

## STOP conditions

Stop and report back (do not improvise) if:

- The code at the locations in "Current state" doesn't match the
  excerpts (the codebase has drifted since this plan was written).
- A step's verification fails twice after a reasonable fix attempt.
- The fix appears to require touching an out-of-scope file.
- Plan 010 has not landed (the loader accessors don't exist) — STOP
  and ask the operator to either land Plan 010 first or refactor
  this plan to add the accessors inline.

## Maintenance notes

- The truncation threshold (6) is arbitrary; bump to 10 if users
  routinely have many skills.
- This plan shows *what* is loaded, not *where from*. A follow-up can
  group by scope (user / project) and add paths. Pi does this in
  `interactive-mode.js:1117-1330`; the formatting work is non-trivial
  and is a follow-up.
- The `RefreshDiscoveries` method is exposed for both the CLI and
  future use by an `/reload` slash command.
