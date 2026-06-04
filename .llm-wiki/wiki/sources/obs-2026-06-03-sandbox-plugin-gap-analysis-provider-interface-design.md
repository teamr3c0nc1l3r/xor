---
type: source
title: "Observation: Sandbox plugin gap analysis: Provider interface design"
slug: obs-2026-06-03-sandbox-plugin-gap-analysis-provider-interface-design
status: observation
created: 2026-06-03
updated: 2026-06-03
relevance: high
observed_at: 2026-06-03T21:45:38.303Z
tags: ["xor", "architecture", "sandbox", "plugins", "gap-analysis"]
source_context: "Gap analysis for plugin-based sandbox architecture in xor agent"
---
# ⭐ Observation: Sandbox plugin gap analysis: Provider interface design
Completed gap analysis for making the sandbox pluggable in xor. Key findings: (1) Sandbox providers should be Go interfaces loaded at compile time, NOT subprocess extensions — subprocess boundary per shell command would be catastrophic for latency. (2) The Operations pattern from the tool system architecture already supports sandbox abstraction via pluggable I/O interfaces. (3) gVisor code (runsc embed, OCI bundle builder, OCI image manager) moves into pkg/sandbox/gvisor with build tags. (4) Profile YAML changes from sandbox.mode to sandbox.provider + sandbox.config with provider-specific config schemas. (5) Platform detection becomes per-provider via AvailableOn() method instead of hardcoded switch. (6) Ship system embeds runsc/rootfs conditionally based on profile's provider selection.
*Relevance: high*

*Context: Gap analysis for plugin-based sandbox architecture in xor agent*

*Tags: xor architecture sandbox plugins gap-analysis*
---
*Observed: 2026-06-03T21:45:38.303Z*