---
type: source
title: "Observation: Pi config gap analysis complete — 7 areas, 10 priority fixes"
slug: obs-2026-06-04-pi-config-gap-analysis-complete-7-areas-10-priority-fixes
status: observation
created: 2026-06-04
updated: 2026-06-04
relevance: high
observed_at: 2026-06-04T23:55:34.238Z
tags: ["configuration", "xor", "pi", "gap-analysis"]
source_context: "Research Pass 1: Comparing Pi config system vs XOR specs"
---
# ⭐ Observation: Pi config gap analysis complete — 7 areas, 10 priority fixes
Completed comprehensive gap analysis comparing Pi's configuration system against XOR's xor-configuration.md, xor-profiles.md, and xor-impl-config-profiles.md specs. Read Pi's settings.md, providers.md, models.md, packages.md, usage.md, custom-provider.md and pi-feature-spec.md sections 3, 5, and 18.

Key findings:
- Pi supports `$ENV_VAR`, `${ENV_VAR}`, and `!command` interpolation in credential and config values
- Pi has a full `compat` system (20+ fields) for provider-specific quirks
- Pi supports `~` expansion with defined resolution base paths
- Pi has `/settings` interactive TUI and `pi config` for package resource management
- Pi supports hot-reload via `/reload` command and auto-reload on `/model` open
- Pi has a credential resolution chain: CLI flag > auth.json > env var > models.json key
- Pi uses deep-merge for nested objects in config inheritance

Gap analysis written to .llm-wiki/wiki/synthesis/gap-analysis-pi-config-vs-xor.md with 10 prioritized fixes.
*Relevance: high*

*Context: Research Pass 1: Comparing Pi config system vs XOR specs*

*Tags: configuration xor pi gap-analysis*
---
*Observed: 2026-06-04T23:55:34.238Z*