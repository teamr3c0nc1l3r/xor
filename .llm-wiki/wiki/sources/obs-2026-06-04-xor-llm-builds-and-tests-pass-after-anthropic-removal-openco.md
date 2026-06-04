---
type: source
title: "Observation: xor-llm builds and tests pass after Anthropic removal + OpenCode Go addition"
slug: obs-2026-06-04-xor-llm-builds-and-tests-pass-after-anthropic-removal-openco
status: observation
created: 2026-06-04
updated: 2026-06-04
relevance: high
observed_at: 2026-06-04T17:55:02.523Z
source_context: "Build and test verification after Anthropic removal and OpenCode Go provider addition"
---
# ⭐ Observation: xor-llm builds and tests pass after Anthropic removal + OpenCode Go addition
Verified that xor/xor-llm builds, vets, and tests clean after removing Anthropic provider and adding the opencodego provider. All 17 tests pass (12 in xorllm, 5 in mock). The opencodego package has no test files yet. No compilation errors or vet warnings. The go.mod has no external dependencies — pure standard library.
*Relevance: high*

*Context: Build and test verification after Anthropic removal and OpenCode Go provider addition*
---
*Observed: 2026-06-04T17:55:02.523Z*