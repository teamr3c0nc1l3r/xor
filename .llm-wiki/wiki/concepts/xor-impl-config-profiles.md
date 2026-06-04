---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# Snowball Phase 7: Config System & Profiles

**Layer:** [[xor-agent]] (Agent Framework)
**Methodology:** Snowball — this phase ends with a testable deliverable.

## Goal

4-layer YAML config (default/global/project/CLI), profile system with extends + deep-merge, profile stacking, lockfile, profile commands.

## Testable Deliverable

`xor --profile secure-coding` loads merged config. Profile extends resolves chain. 4-layer override works correctly.

## Dependencies

Previous snowball phases must be complete before this phase starts.

## Packages

```
xor-cli/: flags.go, config.go, build_plan.go. xor-cli/config/: options_builder.go. xor-cli/profiles/: (profile loading, merge, extends resolution).
```

## Key Interfaces & Types

```go
Config { Provider, Model, Sandbox, Tools, Session, Compaction, UI }. Profile { Name, Extends, Provider, Sandbox, Tools, Extensions, Session, Compaction, UI }. ProfileLoader { Load(name, scopes) -> Profile, ResolveExtends(profile) -> Profile }
```

## Test Plan

go test with test YAML files for extends chains. Manual: xor --profile default,hardened verifies merge order.

## References

- [[xor-agent-loop]]
- [[xor-tool-system]]
- [[xor-session-management]]
- [[*xor-* specs from concept pages]]
