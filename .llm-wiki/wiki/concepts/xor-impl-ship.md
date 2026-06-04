---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# Snowball Phase 12: Ship Pipeline

**Layer:** [[xor-agent]] (Agent Framework)
**Methodology:** Snowball — this phase ends with a testable deliverable.

## Goal

`xor ship` command: resolve profile, compile extensions, generate code, compile binary. Single standalone binary with embedded assets.

## Testable Deliverable

`xor ship --profile minimal` produces a standalone binary that runs on the same platform. Ship with extensions embeds them.

## Dependencies

Previous snowball phases must be complete before this phase starts.

## Packages

```
xor-cli/: ship.go (6-step pipeline). xor-cli/options.go (WithEmbeddedProfile, WithEmbeddedExtensions). build_plan.go.
```

## Key Interfaces & Types

```go
ShipPlan { Profile, Target, Output, IncludePlugins }. ShipPipeline { ResolveProfile(), CompileExtensions(), PullImages(), GenerateCode(), CompileBinary(), Compress() }
```

## Test Plan

Manual: xor ship --profile minimal --output ./dist/. Run ./dist/xor -p "hello". Verify single binary.

## References

- [[xor-agent-loop]]
- [[xor-tool-system]]
- [[xor-session-management]]
- [[*xor-* specs from concept pages]]
