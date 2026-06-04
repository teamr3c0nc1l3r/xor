---
type: source
title: "Ship uses //go:embed code generation, not binary appending"
slug: xor-ship-code-generation-over-binary-appending
status: insight
created: 2026-06-04
updated: 2026-06-04
category: architecture
---
# Ship uses //go:embed code generation, not binary appending
The `xor ship` command generates a Go source tree with `//go:embed` directives for profile YAML, compiled extension binaries, runsc, and OCI rootfs, then compiles via `go build`. This is idiomatic Go, integrates with build cache, supports cross-compilation, and produces a verifiable binary. Not using post-build append approaches like stuffbin which are fragile and tool-specific. See [[xor-ship-system]] and `docs/PASS3-PACKAGING-SHIP.md` §8–9.
*Category: architecture*
---
*Captured: 2026-06-04*
## Related
_Add links to related pages._