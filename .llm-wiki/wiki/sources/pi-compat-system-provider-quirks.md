---
type: source
title: "Pi's provider compat system"
slug: pi-compat-system-provider-quirks
status: insight
created: 2026-06-04
updated: 2026-06-04
category: architecture
---
# Pi's provider compat system
Pi separates provider behavior into a `compat` object with 20+ fields (thinkingFormat, cacheControlFormat, supportsDeveloperRole, requiresToolResultName, etc.) at both provider and model levels. This keeps the core streaming implementations generic while allowing per-provider customization. XOR currently has no equivalent — provider-specific quirks would leak into the streaming layer. [[xor-llm-provider-system]] should adopt a similar `compat` pattern.

Reference: Pi `models.md` "OpenAI Compatibility" and "Anthropic Messages Compatibility" sections.
*Category: architecture*
---
*Captured: 2026-06-04*
## Related
_Add links to related pages._