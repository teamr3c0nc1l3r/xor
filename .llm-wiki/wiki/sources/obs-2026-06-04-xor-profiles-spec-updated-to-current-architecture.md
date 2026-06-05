---
type: source
title: "Observation: xor-profiles spec updated to current architecture"
slug: obs-2026-06-04-xor-profiles-spec-updated-to-current-architecture
status: observation
created: 2026-06-04
updated: 2026-06-04
relevance: medium
observed_at: 2026-06-04T23:58:50.295Z
tags: ["wiki", "xor", "profiles", "architecture"]
source_context: "Updating xor-profiles concept spec to match current config.yaml and plugin sandbox architecture"
---
# 🔍 Observation: xor-profiles spec updated to current architecture
Updated /home/k/Git/Personal/caloric/.llm-wiki/wiki/concepts/xor-profiles.md to match current xor architecture:

1. Added Phase 12 (Ship) feature note — profiles are future, config.yaml is the current main interface
2. Replaced all Anthropic/Claude references with opencodego/deepseek-v4-flash as default provider/model
3. Updated sandbox section from legacy `mode: gvisor` / `mode: none` to plugin-based `provider: local|gvisor` with nested `config` block
4. Updated Model Resolution examples to match current CLI (deepseek:high, *coder* glob patterns)
5. Updated Profile-Aware Binary section to mention sandbox providers bundled as extensions at ship time
6. Kept profile inheritance and deep-merge design intact for future implementation
*Relevance: medium*

*Context: Updating xor-profiles concept spec to match current config.yaml and plugin sandbox architecture*

*Tags: wiki xor profiles architecture*
---
*Observed: 2026-06-04T23:58:50.295Z*