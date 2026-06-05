---
type: source
title: "Observation: Config system review: 2 bugs, 3 minor issues found"
slug: obs-2026-06-05-config-system-review-2-bugs-3-minor-issues-found
status: observation
created: 2026-06-05
updated: 2026-06-05
relevance: high
observed_at: 2026-06-05T00:03:54.378Z
tags: ["config", "review", "bugfix", "xor"]
source_context: "Pass 2 Implementation: config review of xor-cli config system"
---
# ⭐ Observation: Config system review: 2 bugs, 3 minor issues found
Review of xor-cli config system at xor/xor-cli/ found two bugs: (1) env var interpolation silently skips map struct values (ProviderConfig fields in Providers map) because reflect.MapRange returns non-addressable copies; (2) main.go:77 can nil-dereference on providerCfg.BaseURL inside the opencode-go case if the providers map lacks the selected provider entry. Also found: DefaultConfigFromEmbed is unused and inconsistent with DefaultConfig (missing providers map, missing maxToolIterations), ProviderNames() doesn't sort despite claiming sorted output, and ExpandEnv loses ${} braces for unresolvable vars.
*Relevance: high*

*Context: Pass 2 Implementation: config review of xor-cli config system*

*Tags: config review bugfix xor*
---
*Observed: 2026-06-05T00:03:54.378Z*