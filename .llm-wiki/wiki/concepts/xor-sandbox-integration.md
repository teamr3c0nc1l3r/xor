---
type: concept
status: speculative
layer: agent
parent: xor-agent
---

# xor-agent: Sandbox Integration

> WARNING: Speculative - Moved to Future Backlog - The embedded gVisor sandbox described below is no longer part of xor's core architecture. Sandbox is now via provider extensions. See [[xor-plugin-sandbox-provider]].

> **Current architecture:**
> - See [[xor-plugin-sandbox-provider]] for the sandbox provider extension type and router dispatch
> - See [[xor-extension-system]] for the extension framework and subprocess protocol
> - See [[xor-default-plugins]] for the bundled `sandbox-local` provider that ships with xor
> - See [[xor-profiles]] (updated schema) for profile-based sandbox provider selection

> The embedded gVisor design below is retained as a **Legacy Design Reference** for future work on a `sandbox-gvisor` provider extension.

---

## Legacy Design Reference

The following documents the original embedded-gVisor sandbox design. It is preserved here for reference when implementing a gVisor-based sandbox provider extension.

### Original Architecture

```mermaid
graph TD
    subgraph XOR_PROCESS[Xor Agent Process]
        SM[Sandbox Manager]
        OCI[OCI Image Manager]
        BB[Bundle Builder]
        RSE[Embedded runsc Executor]
        OCI --> BB --> RSE
    end
    RSE == launches ==> GVISOR_SUB
    subgraph GVISOR_SUB[gVisor Sandbox]
        SENTRY[runsc / Sentry]
        CMD[Your Command sandboxed]
        GOFER[Gofer FS proxy]
        SENTRY --- CMD
        SENTRY --- GOFER
    end
```

### Components (Legacy)

#### 1. Embedded runsc

The gVisor OCI runtime (`runsc`) was compiled and embedded directly in the Xor binary:

```go
//go:embed runsc-linux-amd64
var runscAMD64 []byte  // ~30MB

//go:embed runsc-linux-arm64
var runscARM64 []byte  // ~30MB
```

#### 2. OCI Image Manager

Handled pulling, caching, and extracting OCI container images using `google/go-containerregistry`:

```go
type ImageManager struct {
    cache *oci.Layout
}

func (m *ImageManager) EnsureImage(ctx context.Context, ref string) (rootfsPath string, err error) {
    // 1. Check cache (OCI layout in ~/.xor/cache/oci/)
    // 2. If not cached: pull via go-containerregistry Crane.Pull()
    // 3. Flatten layers to a rootfs directory via mutate.Extract()
    // 4. Return path
}
```

A default rootfs (minimal busybox/alpine) was embedded in the binary:

```go
//go:embed rootfs.tar.gz
var defaultRootfs []byte
```

#### 3. OCI Bundle Builder

Built an OCI-compliant bundle directory that `runsc` could execute:

```go
type Bundle struct {
    RootFS  string
    Command []string
    Env     map[string]string
    Mounts  []Mount
    Network NetworkMode
    UID     int
    GID     int
}
```

#### 4. Sandbox Executor

Ran commands inside the sandbox and streamed output:

```go
type Sandbox struct {
    Bundle  *Bundle
    Timeout time.Duration
}

func (s *Sandbox) Run(ctx context.Context, command string) (*SandboxResult, error) {
    // 1. Create temp bundle directory
    // 2. Build OCI bundle
    // 3. Extract runsc binary to cache
    // 4. Spawn: runsc --rootless run -bundle <bundle> <id>
    // 5. Stream stdout/stderr to output accumulator
    // 6. Apply truncation (50KB / 2000 line limits)
    // 7. Wait for exit, clean up
}
```

#### 5. Integration with the Agent Loop (Legacy)

```go
func (sm *SandboxManager) ExecuteSandboxed(ctx context.Context, tool Tool, args map[string]any) (*ToolResult, error) {
    command := buildCommand(tool, args)
    sandbox := &Sandbox{
        Bundle: &Bundle{
            RootFS:  sm.getRootFS(),
            Command: []string{"/bin/sh", "-c", command},
            Network: sm.profile.Sandbox.Network,
        },
        Timeout: sm.profile.Sandbox.Timeout,
    }
    result, err := sandbox.Run(ctx, command)
    // Convert sandbox result to ToolResult
}
```

#### 6. Platform Fallback (Legacy)

On macOS/Windows where gVisor doesn't run, the profile auto-downgraded:

```yaml
sandbox:
  mode: none
  reason: "gVisor not available on darwin/arm64 — sandbox disabled"
```

### Why This Design Was Superseded

1. **Tight coupling to gVisor** — Adding a new sandbox backend (Docker, Firecracker, remote SSH) required modifying core agent code and adding profile fields.
2. **Binary bloat** — `//go:embed runsc` added ~30MB unconditionally, even for users who only needed direct exec or Docker.
3. **No runtime selection** — The sandbox backend was compile-time decided; users couldn't switch between gVisor, Docker, and local execution at session start.
4. **Top-level profile schema pollution** — `sandbox.mode`, `sandbox.defaultImage`, `sandbox.network` were first-class profile fields. Each new backend added combinatorial complexity.

### Migrating This Design to an Extension

To implement a `sandbox-gvisor` provider extension from this legacy design:

1. Move `SandboxManager`, `OCIImageManager`, `OCIBundleBuilder`, and `Sandbox` structs into `extensions/sandbox-gvisor/`
2. Wrap with the Extension SDK JSONL protocol handler
3. Embed `runsc` and `rootfs.tar.gz` inside the extension binary (not the main binary)
4. Register as `SandboxProvider` type with capabilities `["linux"]`
5. Test the extension produces identical results to the old embedded path

### References

- [[xor-plugin-sandbox-provider]] — Current sandbox provider design
- [[xor-default-plugins]] — Bundled `sandbox-local` provider
- [[xor-extension-system]] — Extension subprocess protocol
- [[xor-profiles]] — Profile schema (updated)
- [[xor-ship-system]] — Ship pipeline for extension bundling
