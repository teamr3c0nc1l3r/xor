---
type: source
title: "Observation: xor-configuration spec updated with 9 improvements"
slug: obs-2026-06-04-xor-configuration-spec-updated-with-9-improvements
status: observation
created: 2026-06-04
updated: 2026-06-04
relevance: high
observed_at: 2026-06-04T23:57:34.600Z
tags: ["config", "xor-cli", "documentation"]
source_context: "Updating xor-configuration concept spec to match codebase reality"
---
# ⭐ Observation: xor-configuration spec updated with 9 improvements
Updated xor-configuration.md to match actual xor codebase. Changes: (1) example YAML now shows opencodego provider + deepseek-v4-flash model instead of anthropic/claude-sonnet-4, (2) added --list-models flag with example output, (3) expanded providers block with apiType, models whitelist, and full modelOverrides, (4) added Field Reference table, (5) expanded Config struct to include all Go fields (BudgetTokens, Profile, ToolsExpanded, TreeFilterMode, Verbose, ProviderConfig with APIType/Headers/Compat/Overrides), (6) expanded validation notes with specific rules and example error message, (7) added Custom Providers section with YAML example and field reference table, (8) expanded credential resolution chain to 5 levels with specific env var names, (9) expanded config command reference with get/set/list/path/edit subcommands.
*Relevance: high*

*Context: Updating xor-configuration concept spec to match codebase reality*

*Tags: config xor-cli documentation*
---
*Observed: 2026-06-04T23:57:34.600Z*