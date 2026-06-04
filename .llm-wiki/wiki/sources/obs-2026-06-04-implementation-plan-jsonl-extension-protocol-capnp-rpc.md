---
type: source
title: "Observation: Implementation plan: JSONL extension protocol → Capnp RPC"
slug: obs-2026-06-04-implementation-plan-jsonl-extension-protocol-capnp-rpc
status: observation
created: 2026-06-04
updated: 2026-06-04
relevance: high
observed_at: 2026-06-04T00:52:31.048Z
tags: ["capnp", "protocol", "extension", "implementation-plan"]
source_context: "Workflow phase: Replace JSONL with Capn Proto in xor implementation plan"
---
# ⭐ Observation: Implementation plan: JSONL extension protocol → Capnp RPC
Replaced JSONL-based extension protocol with Cap'n Proto RPC throughout xor-implementation-plan.md. Changes: (1) xor-agent/extension/ directory: client.go now Capnp Client, removed protocol.go, added capnp/protocol.capnp schema; (2) xor-extension/sdk/: serve.go is Capnp RPC server, context.go uses Capnp capability call, protocol.go is capnp bootstrap; (3) Library table added capnproto.org/go/capnp/v3 + rpc; (4) Section 7: JSON-RPC protocol replaced with .capnp schema defining Extension + Agent interfaces, object capabilities model, bootstrap flow; (5) JSONL kept for session storage/export only (session JSONL format, session tree, CLI rpc mode). File: .ai/thoughts/xor-implementation-plan.md
*Relevance: high*

*Context: Workflow phase: Replace JSONL with Capn Proto in xor implementation plan*

*Tags: capnp protocol extension implementation-plan*
---
*Observed: 2026-06-04T00:52:31.048Z*