---
type: source
title: "Observation: Go and TypeScript Agent SDK phases added to implementation plan"
slug: obs-2026-06-04-go-and-typescript-agent-sdk-phases-added-to-implementation-p
status: observation
created: 2026-06-04
updated: 2026-06-04
relevance: high
observed_at: 2026-06-04T04:43:21.541Z
tags: ["sdk", "typescript", "go", "agent-sdk", "implementation"]
source_context: "Adding Go and TypeScript Agent SDK phases to xor implementation plan"
---
# ⭐ Observation: Go and TypeScript Agent SDK phases added to implementation plan
Added dual-language Agent SDK to the xor implementation roadmap in the LLM wiki. Go Agent SDK (xor-sdk/go) elevated from minimal extension SDK to full agent framework SDK — developers import xor-sdk/go as a Go module to create agents, register tools, send prompts, and stream responses programmatically; integrated into Phase 5 alongside the Capn Proto extension system. TypeScript Agent SDK added as Phase 14 (xor-impl-sdk-ts) — an npm package (@xor/sdk) that spawns XOR as a subprocess and communicates via Capn Proto RPC over pipes using capnp-ts, with full API surface: Agent class, ResponseStream with async iterator, tool registration, lifecycle hooks, session management. Shared protocol.capnp schema ensures identical wire format between Go and TypeScript. Roadmap now has 15 snowball phases.
*Relevance: high*

*Context: Adding Go and TypeScript Agent SDK phases to xor implementation plan*

*Tags: sdk typescript go agent-sdk implementation*
---
*Observed: 2026-06-04T04:43:21.541Z*