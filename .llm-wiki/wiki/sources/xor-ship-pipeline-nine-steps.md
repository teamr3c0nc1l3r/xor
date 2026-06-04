---
type: source
title: "Ship pipeline: 9-step deterministic build orchestration"
slug: xor-ship-pipeline-nine-steps
status: insight
created: 2026-06-04
updated: 2026-06-04
category: architecture
---
# Ship pipeline: 9-step deterministic build orchestration
The xor ship pipeline has 9 steps: (1) Parse CLI, (2) Resolve Profile (extends chain → deep-merge → flatten), (3) Compile Extensions (go build per target, hash-based cache), (4) Resolve Sandbox Assets (runsc + rootfs per Linux target), (5) Pull OCI Images (optional --cache-image), (6) Generate Go Source Tree (main.go + 3 embed files), (7) Compile Binary (go build with GOOS/GOARCH, -s -w, -trimpath), (8) UPX Compression (optional --compress), (9) Cleanup. Each step is independently skippable. The generated main.go includes //go:embed directives for profile.yaml, extensions/*, runsc-*, and rootfs.tar.gz. See docs/PASS3-PACKAGING-SHIP.md §7.
*Category: architecture*
---
*Captured: 2026-06-04*
## Related
_Add links to related pages._