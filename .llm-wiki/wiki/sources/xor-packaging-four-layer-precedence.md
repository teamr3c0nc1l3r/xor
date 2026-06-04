---
type: source
title: "4-layer config precedence: built-in → global → project → CLI"
slug: xor-packaging-four-layer-precedence
status: insight
created: 2026-06-04
updated: 2026-06-04
category: architecture
---
# 4-layer config precedence: built-in → global → project → CLI
Xor uses a strict 4-layer config precedence: Layer 1 (built-in defaults embedded in binary) → Layer 2 (~/.xor/ global) → Layer 3 (.xor/ project-local, discovered via parent walk up to git root) → Layer 4 (CLI flags strongest). Merge rules: scalars higher wins, lists replace (no auto-merge), maps deep-merge with higher layer keys winning, null values explicitly unset lower-layer keys. The merged config is converted to a BuildPlan via PlanFromConfig() at the composition root, enforcing the DI principle of explicit wiring. See docs/PASS3-PACKAGING-SHIP.md §2.
*Category: architecture*
---
*Captured: 2026-06-04*
## Related
_Add links to related pages._