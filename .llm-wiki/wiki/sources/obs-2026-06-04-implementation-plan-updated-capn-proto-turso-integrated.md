---
type: source
title: "Observation: Implementation plan updated: Capn Proto + Turso integrated"
slug: obs-2026-06-04-implementation-plan-updated-capn-proto-turso-integrated
status: observation
created: 2026-06-04
updated: 2026-06-04
relevance: high
observed_at: 2026-06-04T00:57:12.423Z
tags: ["capnproto", "turso", "implementation", "plan", "technology", "stack"]
source_context: "Integrating Capn Proto RPC and Turso embedded database into xor implementation plan"
---
# ⭐ Observation: Implementation plan updated: Capn Proto + Turso integrated
Updated xor implementation plan at .ai/thoughts/xor-implementation-plan.md with two major technology integrations: (1) Capn Proto RPC (capnproto.org/go/capnp/v3) replaces JSONL as the extension communication protocol — uses object capabilities model over subprocess pipes, full .capnp schema file (Extension callback interface with initialize/tools/call/shutdown methods, Agent bootstrap interface for impure host calls). (2) Turso embedded database (turso.tech/database/tursogo) replaces the Terse binary format for session storage — uses Go standard database/sql interface, purego FFI (no cgo), MVCC concurrent writes, optional Push()/Pull() sync to Turso Cloud. JSONL retained as session export/backup format only (not for extension protocol). Library table updated with both entries and cgo audit. Zero cgo maintained across the project.
*Relevance: high*

*Context: Integrating Capn Proto RPC and Turso embedded database into xor implementation plan*

*Tags: capnproto turso implementation plan technology stack*
---
*Observed: 2026-06-04T00:57:12.423Z*