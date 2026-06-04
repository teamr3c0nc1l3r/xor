---
type: source
title: "Observation: Extension SDK as separate workspace module"
slug: obs-2026-06-04-extension-sdk-as-separate-workspace-module
status: observation
created: 2026-06-04
updated: 2026-06-04
relevance: high
observed_at: 2026-06-04T00:33:56.945Z
tags: ["extension", "sdk", "module-structure"]
source_context: "Pass 3 review: extension system SDK design"
---
# ⭐ Observation: Extension SDK as separate workspace module
The extension SDK (xor-extension/sdk/) is designed as a fourth Go workspace module with zero external dependencies. This prevents extension authors from pulling xor-agent or xor-llm into their go.mod, keeping extension binaries small and avoiding module-version conflicts. The SDK module only imports the Go standard library and defines the Serve(), Extension, Tool, Hook, Command, Context, and Result types.
*Relevance: high*

*Context: Pass 3 review: extension system SDK design*

*Tags: extension sdk module-structure*
---
*Observed: 2026-06-04T00:33:56.945Z*