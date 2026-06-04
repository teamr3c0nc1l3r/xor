---
type: source
title: "Extension compilation cache with SHA256 source hashing"
slug: xor-extensions-compilation-cache
status: insight
created: 2026-06-04
updated: 2026-06-04
category: architecture
---
# Extension compilation cache with SHA256 source hashing
Extensions are compiled Go programs cached in ~/.xor/cache/extensions/ with SHA256 hashing over all source files + go.sum. On source change, hash mismatches trigger recompilation. At ship time, extensions are cross-compiled per-target (GOOS/GOARCH) and embedded via //go:embed. At runtime, embedded extensions are extracted to a temp dir on first run and spawned as subprocesses — identical lifecycle to dev-mode extensions. See docs/PASS3-PACKAGING-SHIP.md §8.
*Category: architecture*
---
*Captured: 2026-06-04*
## Related
_Add links to related pages._