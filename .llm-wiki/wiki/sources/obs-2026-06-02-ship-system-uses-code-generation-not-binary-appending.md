---
type: source
title: "Observation: Ship system uses code generation, not binary appending"
slug: obs-2026-06-02-ship-system-uses-code-generation-not-binary-appending
status: observation
created: 2026-06-02
updated: 2026-06-02
relevance: high
observed_at: 2026-06-02T17:22:29.353Z
tags: ["ship", "build-system", "decision"]
source_context: "LLM Week brainstorm - xor ship architecture design"
---
# ⭐ Observation: Ship system uses code generation, not binary appending
The `xor ship` command generates Go source files with `//go:embed` directives for all assets (profile YAML, compiled extension binaries, runsc, OCI rootfs) then runs `go build`. This is idiomatic Go, integrates with build cache, supports cross-compilation, and produces a verifiable binary. Not using post-build append approaches like stuffbin which are fragile and tool-specific.
*Relevance: high*

*Context: LLM Week brainstorm - xor ship architecture design*

*Tags: ship build-system decision*
---
*Observed: 2026-06-02T17:22:29.353Z*