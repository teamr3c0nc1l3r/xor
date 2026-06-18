# Plan 001: Register WriteTool / EditTool / FindTool / LsTool as default agent tools

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise.
>
> **Drift check (run first)**: `git diff --stat e0fa079..HEAD -- xor-cli/main.go`
> If `xor-cli/main.go` has changed since this plan was written, compare the
> "Current state" excerpts against the live code before proceeding.

## Status

- **Priority**: P1
- **Effort**: S (≤ 1 hour)
- **Risk**: LOW
- **Depends on**: none
- **Category**: direction (gating capability)
- **Planned at**: commit `e0fa079`, 2026-06-16
- **Bead**: `caloric-2ab`

## Why this matters

The xor coding agent can read files, run shell commands, and grep — but
**cannot write files, edit code, list directories, or search by glob**.
Four fully-implemented tools (`WriteTool`, `EditTool`, `FindTool`, `LsTool`)
exist in `xor-agent/tools/` with complete `Execute` functions, JSON Schema
parameters, and (for write/edit) mutation queue integration. They are simply
absent from the `defaultTools` slice in `xor-cli/main.go:190-193`.

The LLM is never told about them, so it can never call them. For every file
modification the agent wants to perform, it falls back to `bash echo/cat`,
which is less reliable, has no mutation queue serialization, and bypasses the
audit trail of structured tool calls. The fix is four lines.

## Current state

`xor-cli/main.go:188-196` (verify the line numbers against your tree, they
may have shifted by 1–2 lines):

```go
defaultTools := []tools.ToolDefinition{
    tools.ReadTool(),
    tools.BashTool(),
    tools.GrepTool(),
}

agent := xoragent.NewAgent(xoragent.AgentConfig{
    Provider:     provider,
    Model:        model,
    MaxTokens:    agentMaxTokens,
    Tools:        defaultTools,
    ...
```

The four missing tools exist and are exported:

- `xor-agent/tools/write.go:13` — `func WriteTool() ToolDefinition`
- `xor-agent/tools/edit.go:14` — `func EditTool() ToolDefinition`
- `xor-agent/tools/find.go:11` — `func FindTool() ToolDefinition`
- `xor-agent/tools/ls.go:12` — `func LsTool() ToolDefinition`

All four compile, have complete `Execute` functions, and (per the audit)
integrate with the mutation queue for write/edit. They are dead code at the
agent's runtime boundary.

The full tools list (per `xor-agent/tools/types.go`) is `bash`, `read`,
`write`, `edit`, `grep`, `find`, `ls`, plus `registry` and `truncation`
(internal). After this plan, all 6 user-facing tools will be registered.

## Commands you will need

| Purpose   | Command                                | Expected on success |
|-----------|----------------------------------------|---------------------|
| Build     | `cd xor && go build ./...`             | exit 0               |
| Test      | `cd xor && go test ./xor-agent/...`    | all pass             |
| Vet       | `cd xor && go vet ./...`               | exit 0               |
| Manual    | `cd xor && go run ./xor-cli -p "list the files in the current directory"` | agent calls `ls` and prints result |

## Scope

**In scope** (the only files you should modify):

- `xor-cli/main.go` — add 4 lines to `defaultTools` slice

**Out of scope** (do NOT touch):

- `xor-agent/tools/*.go` — the tools themselves are complete; do not modify
- `xor-agent/agent.go` — the agent loop already handles arbitrary tool counts
- The mutation queue — wired through `edit.go`/`write.go` already
- Adding new tools beyond the four named

## Git workflow

- Branch: `fix/register-missing-tools` (matches the project's `fix/name` convention from `AGENTS.md`)
- One commit: `fix(cli): register WriteTool/EditTool/FindTool/LsTool as default agent tools`
- Do NOT push or open a PR unless the operator instructed it

## Steps

### Step 1: Add the four tool registrations

Edit `xor-cli/main.go` to add the four tool constructors to the `defaultTools`
slice. Preserve the existing order (Read, Bash, Grep) and append the new ones
in alphabetical order to keep the diff readable:

```go
defaultTools := []tools.ToolDefinition{
    tools.ReadTool(),
    tools.BashTool(),
    tools.GrepTool(),
    tools.WriteTool(),
    tools.EditTool(),
    tools.FindTool(),
    tools.LsTool(),
}
```

**Verify**: `cd xor && go build ./...` → exit 0, no errors

### Step 2: Build and run smoke test

Build the CLI and verify the agent can discover the new tools by sending a
prompt that would only succeed with one of them.

**Verify**: `cd xor && go build -o /tmp/xor-cli-test ./xor-cli && /tmp/xor-cli-test --list-tools 2>&1 | grep -E "^(write|edit|find|ls)$" | wc -l` → `4`

(If `--list-tools` doesn't exist, use `-p "List the files in the current
directory"` and confirm via a manual run that the agent picks the `ls` tool.)

### Step 3: Run the full test suite

**Verify**: `cd xor && go test ./...` → all existing tests pass; no regressions

### Step 4: Commit

Stage only `xor-cli/main.go`. Commit with the message above.

**Verify**: `git show HEAD --stat` → exactly 1 file changed, 4 lines added

## Test plan

This plan does not add new tests; it registers existing tools. Add a smoke
test as part of this plan if and only if you can do it without scope creep:

- Optional: add `xor-cli/main_test.go` containing a `TestDefaultToolsIncludeAll`
  that imports `tools`, builds the same `defaultTools` slice (or a refactored
  helper), and asserts the 6 names. Only do this if the helper refactor is
  trivial — otherwise leave it for Plan 005 (tools tests).

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `cd xor && go build ./...` exits 0
- [ ] `cd xor && go vet ./...` exits 0
- [ ] `cd xor && go test ./...` exits 0 with no new failures
- [ ] `grep -c 'tools\.\(Read\|Bash\|Grep\|Write\|Edit\|Find\|Ls\)Tool()' xor-cli/main.go` returns `7`
- [ ] `git status` shows only `xor-cli/main.go` modified
- [ ] Bead `caloric-2ab` status set to closed (per `bd` workflow at session end)

## STOP conditions

Stop and report back (do not improvise) if:

- The code at `xor-cli/main.go:188-196` doesn't match the excerpt above (drift)
- `go build` fails with an import cycle or missing symbol after the change
- A test that was passing in the baseline now fails (regression)
- The four tool constructors are no longer exported in their respective files
- A required dependency change to `go.mod` is needed (this should be a 4-line, no-deps change)

## Maintenance notes

- If a new tool is added in the future, follow this same pattern — append to
  `defaultTools` and rely on the agent loop to expose it to the LLM
- If a tool should NOT be exposed by default (e.g., a destructive admin tool),
  introduce a separate `optionalTools` slice with a config flag rather than
  silently dropping it
- Future Plan 005 (tools tests) will exercise each of these via table-driven
  tests; the registration here is the prerequisite
