---
type: source
title: "Observation: Plugin sandbox design complete"
slug: obs-2026-06-03-plugin-sandbox-design-complete
status: observation
created: 2026-06-03
updated: 2026-06-03
relevance: high
observed_at: 2026-06-03T21:47:09.735Z
tags: ["xor", "sandbox", "architecture", "extension", "proposal"]
source_context: "Designing the default plugins collection for xor"
---
# ⭐ Observation: Plugin sandbox design complete
Completed a comprehensive design for xor's plugin-based sandbox architecture at .ai/proposals/002-plugin-sandbox-architecture-design.md (~60KB). Covers: new SandboxProvider extension type (protobuf + JSON Schema capability registration), agent dispatch via SandboxRouter (sequence diagram), new profile YAML schema, the "local" default provider implementation (simple os/exec), Docker/gVisor provider structure, 5-phase migration path from embedded sandbox, and ship system bundling of provider extensions. Key architectural insight: the SandboxRouter is a thin dispatch-only component — all sandbox implementation logic lives in extensions.
*Relevance: high*

*Context: Designing the default plugins collection for xor*

*Tags: xor sandbox architecture extension proposal*
---
*Observed: 2026-06-03T21:47:09.735Z*