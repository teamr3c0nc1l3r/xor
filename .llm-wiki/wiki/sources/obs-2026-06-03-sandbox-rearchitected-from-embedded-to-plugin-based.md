---
type: source
title: "Observation: Sandbox rearchitected from embedded to plugin-based"
slug: obs-2026-06-03-sandbox-rearchitected-from-embedded-to-plugin-based
status: observation
created: 2026-06-03
updated: 2026-06-03
relevance: high
observed_at: 2026-06-03T21:58:42.021Z
tags: ["sandbox", "plugin", "extension", "architecture", "xor"]
source_context: "Workflow: sandbox-to-plugin redesign for xor project"
---
# ⭐ Observation: Sandbox rearchitected from embedded to plugin-based
The xor sandbox subsystem has been rearchitected: the embedded gVisor design (runsc via //go:embed, OCI bundle building, go-containerregistry) is now marked as speculative/future backlog. Sandbox functionality is provided by pluggable sandbox provider extensions communicating via the extension system's JSONL subprocess protocol. Three wiki pages were updated/created: xor-sandbox-integration.md (status: speculative, content preserved as Legacy Design Reference), xor-plugin-sandbox-provider.md (new - SandboxProvider extension type definition, tool routing, profile schema, local/docker/gvisor provider specs, migration path), xor-default-plugins.md (new - catalog of shipped plugins: sandbox-local, sandbox-docker, tools-edit, tools-bash; installation mechanism, plugin lifecycle).
*Relevance: high*

*Context: Workflow: sandbox-to-plugin redesign for xor project*

*Tags: sandbox plugin extension architecture xor*
---
*Observed: 2026-06-03T21:58:42.021Z*