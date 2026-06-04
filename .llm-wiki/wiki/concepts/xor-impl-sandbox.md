---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# Snowball Phase 6: Sandbox Provider

**Layer:** [[xor-agent]] (Agent Framework)
**Methodology:** Snowball — this phase ends with a testable deliverable.

## Goal

SandboxProvider interface, local provider (os/exec), tool routing via sandboxed list in profile, provider selection at session start.

## Testable Deliverable

Tools marked sandboxed in profile run through local sandbox provider. Non-sandboxed tools run directly. Bash tool isolates via sandbox.

## Dependencies

Previous snowball phases must be complete before this phase starts.

## Packages

```
xor-agent/sandbox/: provider.go, local.go, router.go
```

## Key Interfaces & Types

```go
SandboxProvider { Name() -> string, Capabilities() -> Capabilities, Execute(ctx, Command, ExecuteOptions) -> Result }. SandboxRouter { Execute(ctx, tool, args) -> Result }. Capabilities { Network, Writable, Platforms, Mounts, UserNamespace }
```

## Test Plan

go test ./xor-agent/sandbox/... with LocalProvider. Manual: configure bash as sandboxed, verify exec.Command is used.

## References

- [[xor-agent-loop]]
- [[xor-tool-system]]
- [[xor-session-management]]
- [[*xor-* specs from concept pages]]
