---
type: source
title: "Observation: Profiles support inheritance with deep-merge"
slug: obs-2026-06-02-profiles-support-inheritance-with-deep-merge
status: observation
created: 2026-06-02
updated: 2026-06-02
relevance: medium
observed_at: 2026-06-02T17:22:29.378Z
tags: ["profiles", "design"]
source_context: "LLM Week brainstorm - profile system design"
---
# 🔍 Observation: Profiles support inheritance with deep-merge
Profile system uses `extends` field for single inheritance. Merge rules: scalars child wins, lists child replaces parent (no auto-merge), maps deep-merged with child keys winning. Multiple profiles can be layered at runtime via `--profile a,b,c` (left-to-right merge). The shipped binary's embedded profile provides defaults that can still be overridden by user profiles on disk.
*Relevance: medium*

*Context: LLM Week brainstorm - profile system design*

*Tags: profiles design*
---
*Observed: 2026-06-02T17:22:29.378Z*