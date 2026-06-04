---
type: source
title: "Observation: Extension system design: Pass 3 review complete"
slug: obs-2026-06-04-extension-system-design-pass-3-review-complete
status: observation
created: 2026-06-04
updated: 2026-06-04
relevance: high
observed_at: 2026-06-04T00:33:56.908Z
tags: ["extension", "subsystem", "design", "pass3"]
source_context: "Pass 3 review: extension system"
---
# ⭐ Observation: Extension system design: Pass 3 review complete
Completed Pass 3 review and detailed design of xor's extension system. Design covers: ExtensionManager with full lifecycle (Load→Start→Shutdown→Reload), three-tier discovery (project→user→ship), 3-goroutine subprocess lifecycle (stdin writer, stdout reader, health monitor), JSONL protocol with request correlation, Go SDK in a separate zero-dep module (xor-extension), ship-mode embedding via //go:embed code generation, and error isolation guarantees. Design written to docs/extension-system-design.md. The SDK is kept as a separate workspace module to avoid pulling xor-agent or xor-llm deps into extension binaries.
*Relevance: high*

*Context: Pass 3 review: extension system*

*Tags: extension subsystem design pass3*
---
*Observed: 2026-06-04T00:33:56.908Z*