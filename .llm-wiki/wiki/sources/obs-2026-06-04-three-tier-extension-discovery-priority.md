---
type: source
title: "Observation: Three-tier extension discovery priority"
slug: obs-2026-06-04-three-tier-extension-discovery-priority
status: observation
created: 2026-06-04
updated: 2026-06-04
relevance: high
observed_at: 2026-06-04T00:33:56.985Z
tags: ["extension", "discovery", "search-priority"]
source_context: "Pass 3 review: extension system discovery"
---
# ⭐ Observation: Three-tier extension discovery priority
Extension discovery follows a strict priority order: (1) project-local .xor/extensions/<name>/, (2) user-wide ~/.xor/extensions/<name>/, (3) ship-embedded binaries (via //go:embed). First match wins, so project-specific overrides are always preferred. Each discovered extension has a SourceDir (for dev recompilation) and a BinaryPath (in cache). Ship-embedded extensions skip compilation entirely.
*Relevance: high*

*Context: Pass 3 review: extension system discovery*

*Tags: extension discovery search-priority*
---
*Observed: 2026-06-04T00:33:56.985Z*