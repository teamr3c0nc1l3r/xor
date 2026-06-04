---
type: concept
status: draft
created: 2026-06-02
layer: cli
parent: xor-cli
---

# xor-cli: Ship System

**Layer:** [[xor-cli]] (CLI Layer)
**Source:** LLM Week brainstorm 2026-06-02

The Ship system compiles profiles, extensions, sandbox runtime, and the agent engine into a **single self-contained Go binary** for distribution. This is Xor's deployment pipeline.

## Concept

```
xor ship --profile secure-coding --target linux/amd64,linux/arm64 --output ./dist/
```

Takes a user's development configuration and produces standalone, cross-platform binaries that contain everything needed to run. The output binary is a **Xor appliance** — copy it to any machine and it works.

## What Gets Baked In

```mermaid
mindmap
  root((my-agent))
    Xor agent engine (Go compiled)
    Profile configuration (embedded YAML)
    Extension binaries
      code-review
      vuln-scan
    runsc (gVisor OCI runtime)
      runsc-linux-amd64
      runsc-linux-arm64
    Default OCI rootfs (busybox/alpine)
    OCI image cache
```

## Build Pipeline

```mermaid
flowchart LR
    subgraph RESOLVE["Step 1: Resolve Profile"]
        R1["Read profile.yaml -> follow extends chain -> deep-merge"]
    end
    subgraph COMPILE["Step 2: Compile Extensions"]
        C1["For each extension: go build -> embed source"]
    end
    subgraph PULL["Step 3: Pull OCI Images"]
        P1["For each image: crane.Pull() -> flatten -> cache"]
    end
    subgraph GENERATE["Step 4: Generate Code"]
        G1["Create temp Go module with go.mod, main.go, embed_*.go"]
    end
    subgraph COMPILE_BIN["Step 5: Compile Binary"]
        CB1["GOOS=linux GOARCH=amd64 go build -o ./dist/"]
    end
    subgraph COMPRESS["Step 6: (Optional) UPX Compression"]
        CM1["upx --best ./dist/my-agent"]
    end
    RESOLVE --> COMPILE --> PULL --> GENERATE --> COMPILE_BIN --> COMPRESS
```

### Generated Code

The generated `main.go` is a thin entrypoint that detects embedded assets:

```go
package main

import (
    "xor-cli"
    _ "embed"
)

//go:embed profile.yaml
var profileYAML string

//go:embed extensions/*
var extensionsFS embed.FS

//go:embed runsc-linux-amd64
var runscAMD64 []byte

//go:embed runsc-linux-arm64
var runscARM64 []byte

//go:embed rootfs.tar.gz
var rootfs []byte

func main() {
    // Detect embedded assets and inject them
    opts := []xor.Option{
        xor.WithEmbeddedProfile(profileYAML),
        xor.WithEmbeddedExtensions(extensionsFS),
        xor.WithEmbeddedRunsc(runscAMD64, runscARM64),
        xor.WithEmbeddedRootfs(rootfs),
    }
    xor.RunWithOptions(opts)
}
```

## CLI Usage

```bash
# Basic: ship a profile to a binary
xor ship --profile secure-coding

# Specify targets (default: host OS/arch)
xor ship --profile secure-coding --target linux/amd64

# Multiple targets
xor ship --profile secure-coding --target linux/amd64,linux/arm64,darwin/amd64

# Custom output directory
xor ship --profile secure-coding --output ./dist/

# Custom binary name
xor ship --profile secure-coding --output ./dist/my-security-agent

# Include specific OCI images pre-cached in the binary
xor ship --profile data-science --cache-image python:3.12 --cache-image pytorch:latest

# Build without sandbox (smaller binary, no runsc embedded)
xor ship --profile simple --no-sandbox

# Compress output with UPX
xor ship --profile secure-coding --compress

# Verbose output
xor ship --profile secure-coding --verbose
```

## Output Structure

```
./dist/
├── my-agent-linux-amd64          # ~45MB (with runsc + rootfs)
├── my-agent-linux-arm64          # ~45MB
└── my-agent-darwin-amd64         # ~15MB (no runsc, sandbox disabled)
```

## Binary Size Breakdown

| Component | Size (compressed) | Notes |
|-----------|-------------------|-------|
| Xor agent engine | ~15MB | Compiled Go binary |
| Profile YAML | ~1KB | Negligible |
| Extensions (compiled) | ~5-10MB | Per extension binary |
| runsc (Linux amd64) | ~30MB | Embedded gVisor OCI runtime |
| runsc (Linux arm64) | ~30MB | Only if targeting arm64 |
| Default rootfs (alpine) | ~5MB | Squashfs or tar.gz |
| Extra OCI images | varies | Per cached image |

## Per-Architecture Behavior

| Target | runsc | Sandbox | Notes |
|--------|-------|---------|-------|
| `linux/amd64` | ✅ Embedded | Full gVisor | Primary target |
| `linux/arm64` | ✅ Embedded | Full gVisor | ARM servers, Raspberry Pi |
| `darwin/amd64` | ❌ | Disabled | macOS Intel |
| `darwin/arm64` | ❌ | Disabled | macOS Apple Silicon |
| `windows/amd64` | ❌ | Disabled | Windows (WSL2 user) |

On platforms without runsc, the sandbox mode is automatically downgraded to `none` with a warning. Users can still run the agent — they just don't get the sandbox isolation.

## Shipping Workflow

```
# Development: iterate on profile + extensions
vim ~/.xor/profiles/secure-coding.yaml
vim ~/.xor/extensions/code-review/main.go

# Test locally
xor --profile secure-coding "analyze this"

# Ship to a team or CI server
xor ship --profile secure-coding --target linux/amd64 --output ./dist/
scp ./dist/my-agent-linux-amd64 user@server:/usr/local/bin/
ssh user@server "my-agent-linux-amd64 'review this PR'"

# Ship to a different arch
xor ship --profile secure-coding --target linux/arm64 --output ./dist/
scp ./dist/my-agent-linux-arm64 pi@raspberry-pi:/usr/local/bin/
```

## Design Decisions

### Why code generation instead of appending to the binary?
**Go's `//go:embed`** is the idiomatic Go approach. It's well-understood, type-safe, and integrates with Go's build cache. Post-build appending (like `stuffbin`) is fragile and tool-specific.

### Why compile extensions at ship time instead of reusing dev binaries?
Extensions compiled on the dev machine may link against different library versions than what the target needs. Recompiling at ship time ensures ABI compatibility and allows cross-compilation for different targets.

### Why bundle runsc instead of requiring it on the host?
The user's core vision is a single binary that works everywhere. Requiring `runsc` installation on the target defeats that. Embedding it adds size but eliminates a dependency.

## References

- [[xor-profiles]]
- [[xor-extension-system]]
- [[xor-plugin-sandbox-provider]]
- [[xor-sandbox-integration]]
- [[xor-configuration]]
