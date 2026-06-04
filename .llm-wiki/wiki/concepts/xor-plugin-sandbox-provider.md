---
type: concept
status: draft
layer: agent
parent: xor-extension-system
---

# xor-agent: Plugin Sandbox Provider

**Layer:** [[xor-agent]] (Agent Framework)
**Parent:** [[xor-extension-system]]

## Concept

Sandbox providers are extensions that isolate command execution for the xor agent. Rather than embedding a single sandbox backend (e.g., gVisor) directly in the agent binary, sandbox functionality is provided by **sandbox provider extensions** that communicate via the same JSONL subprocess protocol as tool, hook, and command extensions.

This architecture decouples sandbox implementation from the agent core, allowing users to select, compose, and swap sandbox backends at session startup without recompiling the agent binary.

```mermaid
graph TD
    subgraph XAGENT[Xor Agent]
        PROFILE[Profile selects sandbox.provider: docker]
        ROUTER[Sandbox Router]
        LOCAL[sandbox-local subprocess]
        DOCKER[sandbox-docker subprocess]
        GVISOR[sandbox-gvisor subprocess]
        PROFILE --> ROUTER
        ROUTER --> LOCAL
        ROUTER --> DOCKER
        ROUTER --> GVISOR
    end
```

## SandboxProvider Interface

The agent core defines the `SandboxProvider` interface that every sandbox extension implements:

```go
// xor-agent/sandbox/provider.go

// Capabilities describes what a sandbox provider supports.
type Capabilities struct {
    // Network access levels: "none", "outbound", "full"
    Network string `json:"network"`
    // Whether the sandbox filesystem is writable
    Writable bool `json:"writable"`
    // Supported platform(s): "linux", "darwin", "windows"
    Platforms []string `json:"platforms"`
    // Whether file mounting is supported
    Mounts bool `json:"mounts"`
    // Whether user namespace remapping is supported
    UserNamespace bool `json:"userNamespace"`
    // Arbitrary capability tags for future extensions
    Tags []string `json:"tags"`
}

// Command describes a command to execute inside the sandbox.
type Command struct {
    // Shell command string
    Command string `json:"command"`
    // Working directory inside sandbox
    Dir string `json:"dir,omitempty"`
    // Environment variables
    Env map[string]string `json:"env,omitempty"`
    // Timeout in seconds
    Timeout int `json:"timeout,omitempty"`
    // Stdin content
    Stdin string `json:"stdin,omitempty"`
}

// Result is returned by Execute.
type Result struct {
    Stdout   string `json:"stdout"`
    Stderr   string `json:"stderr"`
    ExitCode int    `json:"exitCode"`
    // Whether output was truncated
    Truncated bool `json:"truncated,omitempty"`
    // Error message if the sandbox itself failed (not the command)
    Error string `json:"error,omitempty"`
}

// SandboxProvider is the interface sandbox extensions implement.
type SandboxProvider interface {
    // Name returns the provider name (e.g., "local", "docker", "gvisor")
    Name() string
    // Capabilities returns what this provider supports.
    Capabilities() Capabilities
    // Execute runs a command inside the sandbox and returns the result.
    Execute(ctx context.Context, command Command, opts ExecuteOptions) (*Result, error)
}

type ExecuteOptions struct {
    // Path to a working directory to mount/bind
    WorkDir string `json:"workDir,omitempty"`
    // Resource limits
    MemoryMB int `json:"memoryMb,omitempty"`
    CPUShares int `json:"cpuShares,omitempty"`
    // Additional mounts from host
    Mounts []Mount `json:"mounts,omitempty"`
    // Network policy override
    Network string `json:"network,omitempty"`
}
```

The agent does not call `SandboxProvider.Execute` directly for every tool. Instead, the tool router determines which tools should be sandboxed and dispatches accordingly (see Tool Execution Routing below).

### Sandbox Provider Extension Type

The extension system registers `sandbox` as a first-class extension type, alongside the existing `tool`, `hook`, `command`, and `render` types:

| Extension Type | Registry Key | Lifecycle |
|----------------|-------------|-----------|
| `tool` | Registers LLM-callable tools | Per session |
| `hook` | Listens to agent lifecycle events | Per session |
| `command` | Registers `/slash` commands | Per session |
| `render` | Custom TUI message rendering | Per session |
| **`sandbox`** | **Provides command isolation** | **Per session** |

A sandbox provider extension declares itself with:

```go
// In the extension's Initialize response:
{
    "capabilities": {
        "type": "sandbox",
        "sandbox": {
            "name": "docker",
            "capabilities": {
                "network": "full",
                "writable": true,
                "platforms": ["linux", "darwin"],
                "mounts": true,
                "userNamespace": false
            }
        }
    }
}
```

The same JSONL subprocess protocol used by tool extensions carries sandbox execution requests:

```json
// Agent → Sandbox Extension: Execute command
{
    "id": "sbx-1",
    "method": "sandbox/execute",
    "params": {
        "command": {
            "command": "go build ./...",
            "dir": "/work",
            "timeout": 120
        },
        "opts": {
            "workDir": "/home/user/project",
            "network": "none",
            "memoryMb": 2048
        }
    }
}

// Sandbox Extension → Agent: Result
{
    "id": "sbx-1",
    "result": {
        "stdout": "...build output...",
        "stderr": "",
        "exitCode": 0,
        "truncated": false
    }
}
```

## Tool Execution Routing

The agent determines whether a tool should be sandboxed based on the active profile's sandbox configuration. The routing logic lives in the agent's tool dispatch:

```go
// xor-agent/agent.go (simplified routing)

func (a *Agent) ExecuteTool(ctx context.Context, call ToolCall) *ToolResult {
    profile := a.activeProfile

    // Check if this tool is configured to run sandboxed
    shouldSandbox := false
    for _, name := range profile.Tools.Sandboxed {
        if name == call.Name {
            shouldSandbox = true
            break
        }
    }

    if shouldSandbox {
        // Resolve the active sandbox provider
        provider, ok := a.sandboxProviders[profile.Sandbox.Provider]
        if !ok {
            return errorResult("sandbox provider %q not loaded", profile.Sandbox.Provider)
        }

        // Build the command from the tool call
        command := buildCommand(call)

        // Execute via sandbox provider
        cmd := Command{
            Command: command,
            Timeout: profile.Sandbox.Config.Timeout,
            Env:     profile.Sandbox.Config.Env,
        }
        opts := ExecuteOptions{
            WorkDir: a.cwd,
            Network: profile.Sandbox.Config.Network,
        }

        result, err := provider.Execute(ctx, cmd, opts)
        if err != nil {
            return errorResult("sandbox execution failed: %v", err)
        }

        return convertSandboxResult(result)
    }

    // Not sandboxed — execute directly
    return a.tools[call.Name].Execute(ctx, call.Args)
}
```

### Tool Sandbox Configuration in Profiles

A profile declares which tools should run sandboxed:

```yaml
tools:
  builtin: [read, write, edit, grep, find, ls]
  sandboxed: [bash]           # ← only 'bash' runs inside the sandbox

sandbox:
  provider: local             # ← which sandbox provider to use
  config:
    timeout: 30
    network: none
```

The agent checks `tools.sandboxed` at dispatch time. If a tool is listed, it is routed through the active sandbox provider; otherwise, it runs directly.

## Profile YAML Schema

The sandbox-related fields in the profile schema were restructured from the embedded-gVisor design to support pluggable providers:

### Old Schema (Legacy — Embedded gVisor)

```yaml
sandbox:
  mode: gvisor              # enum: none, gvisor
  defaultImage: "alpine:latest"
  network: none
  writable: false
```

Problems:
- `mode` was tied to a single backend implementation
- Each new backend required new enum values and branching logic
- `defaultImage` was gVisor-specific
- No mechanism for backend-specific configuration

### New Schema (Current — Plugin-based)

```yaml
sandbox:
  provider: local           # string: name of a sandbox extension
  config:
    timeout: 30             # seconds (applies to all providers)
    network: none           # "none", "outbound", "full"
    memoryMb: 2048          # memory limit (provider-dependent)
    cpuShares: 512          # CPU shares (provider-dependent)
    # Provider-specific config goes here
    # e.g. for sandbox-docker:
    #   image: "ubuntu:22.04"
    #   volumes: ["/data:/data"]
    # e.g. for sandbox-gvisor:
    #   rootfs: "alpine:latest"
    #   writable: false
```

The `provider` field is a string that matches the name of a registered sandbox extension. The `config` block contains both generic configuration (timeout, network, memoryMb, cpuShares) and provider-specific keys.

### Migration Table

| Old Field | New Location | Notes |
|-----------|-------------|-------|
| `sandbox.mode` | `sandbox.provider` | String value, names an extension |
| `sandbox.defaultImage` | `sandbox.config.image` | Provider-specific, ignored by `local` |
| `sandbox.network` | `sandbox.config.network` | Same semantics, moved into config |
| `sandbox.writable` | `sandbox.config.writable` | Provider-specific capability |
| *(none)* | `sandbox.config.timeout` | New, moved from sandbox executor |
| *(none)* | `sandbox.config.memoryMb` | New, resource limit |
| *(none)* | `sandbox.config.cpuShares` | New, resource limit |

## Local Default Provider

`sandbox-local` is the built-in default sandbox provider that ships with xor. It uses `os/exec` to run commands directly on the host with **no isolation**. It is always available and requires no dependencies.

### Capabilities

```json
{
    "name": "local",
    "capabilities": {
        "network": "full",
        "writable": true,
        "platforms": ["linux", "darwin", "windows"],
        "mounts": false,
        "userNamespace": false
    }
}
```

### Implementation

```go
// xor-agent/tools/sandbox_local.go (simplified)

type LocalProvider struct{}

func (p *LocalProvider) Name() string { return "local" }

func (p *LocalProvider) Capabilities() Capabilities {
    return Capabilities{
        Network:  "full",
        Writable: true,
        Platforms: []string{"linux", "darwin", "windows"},
    }
}

func (p *LocalProvider) Execute(ctx context.Context, cmd Command, opts ExecuteOptions) (*Result, error) {
    ctx, cancel := context.WithTimeout(ctx, time.Duration(cmd.Timeout)*time.Second)
    defer cancel()

    execCmd := exec.CommandContext(ctx, "/bin/sh", "-c", cmd.Command)
    execCmd.Dir = cmd.Dir

    for k, v := range cmd.Env {
        execCmd.Env = append(execCmd.Env, k+"="+v)
    }

    var stdout, stderr bytes.Buffer
    execCmd.Stdout = &stdout
    execCmd.Stderr = &stderr

    err := execCmd.Run()
    exitCode := 0
    if err != nil {
        if exitErr, ok := err.(*exec.ExitError); ok {
            exitCode = exitErr.ExitCode()
        } else {
            return nil, err
        }
    }

    out := stdout.String()
    errOut := stderr.String()
    truncated := false

    // Apply truncation limits
    const maxBytes = 50 * 1024
    const maxLines = 2000
    if len(out) > maxBytes || strings.Count(out, "\n") > maxLines {
        out = out[:maxBytes]
        truncated = true
    }

    return &Result{
        Stdout:   out,
        Stderr:   errOut,
        ExitCode: exitCode,
        Truncated: truncated,
    }, nil
}
```

### When to Use

| Use Case | Recommendation |
|----------|---------------|
| Local development, trusted code | `sandbox-local` is ideal — zero overhead |
| Codebase analysis | No sandbox needed, use `local` |
| Any untrusted execution | Switch to `sandbox-docker` or `sandbox-gvisor` |

The `local` provider is referenced as `sandbox.provider: local` in profiles and is the default if no sandbox provider is specified.

## Docker Provider (Speculative)

`sandbox-docker` is a reference design for a Docker-based sandbox provider extension. It uses the Docker CLI or SDK to run commands in ephemeral containers.

### Capabilities

```json
{
    "name": "docker",
    "capabilities": {
        "network": "full",
        "writable": true,
        "platforms": ["linux", "darwin"],
        "mounts": true,
        "userNamespace": false
    }
}
```

### Implementation Sketch

```go
// extensions/sandbox-docker/main.go (speculative)

// Uses the Docker SDK (github.com/docker/docker/client)
type DockerProvider struct {
    client *client.Client
}

func (p *DockerProvider) Execute(ctx context.Context, cmd Command, opts ExecuteOptions) (*sandbox.Result, error) {
    // 1. Create container from configured image
    // 2. Mount workDir as a bind mount
    // 3. Set resource limits (memory, CPU)
    // 4. Start container with command
    // 5. Attach to stdout/stderr streams
    // 6. Wait for exit
    // 7. Collect logs
    // 8. Remove container
    // 9. Return Result
}
```

### Configuration

```yaml
sandbox:
  provider: docker
  config:
    timeout: 60
    network: outbound
    memoryMb: 4096
    # Docker-specific:
    image: "ubuntu:22.04"
    volumes:
      - "/data/cache:/cache:ro"
    env:
      - "HOME=/tmp"
```

### Dependencies

- Docker Engine running on the host
- Docker CLI or SDK (`github.com/docker/docker/client`)

### When to Use

| Use Case | Recommendation |
|----------|---------------|
| Isolated builds | Full filesystem isolation, reproducible |
| Testing untrusted code | Stronger than local, container-level isolation |
| Multi-language environments | Each container can have different toolchains |

## gVisor Provider (Speculative)

`sandbox-gvisor` is a reference design showing how the older embedded gVisor sandbox design can be extracted into a standalone extension. It uses gVisor's `runsc` OCI runtime for kernel-level isolation.

### Capabilities

```json
{
    "name": "gvisor",
    "capabilities": {
        "network": "outbound",
        "writable": false,
        "platforms": ["linux"],
        "mounts": true,
        "userNamespace": true
    }
}
```

### Implementation Sketch

```go
// extensions/sandbox-gvisor/main.go (speculative)

//go:embed runsc-linux-amd64
var runscAMD64 []byte

//go:embed rootfs.tar.gz
var defaultRootfs []byte

type GvisorProvider struct {
    runscPath string
    rootfsPath string
}

func (p *GvisorProvider) Execute(ctx context.Context, cmd Command, opts ExecuteOptions) (*sandbox.Result, error) {
    // 1. Extract runsc binary to temp location if not cached
    // 2. Extract rootfs to temp directory
    // 3. Build OCI bundle spec (config.json + rootfs)
    // 4. Spawn: runsc --rootless run -bundle <bundle> <id>
    // 5. Stream stdout/stderr
    // 6. Apply truncation limits
    // 7. Return Result
}
```

### Configuration

```yaml
sandbox:
  provider: gvisor
  config:
    timeout: 30
    network: none
    # gVisor-specific:
    rootfs: "alpine:latest"     # OCI image reference for rootfs
    writable: false
    hostname: "sandbox"
```

### Dependencies

- Linux host (amd64 or arm64)
- `runsc` binary (bundled in the extension)
- OCI rootfs (bundled or pulled at runtime)

### When to Use

| Use Case | Recommendation |
|----------|---------------|
| Security-sensitive workloads | Strongest isolation, kernel-level sandbox |
| Multi-tenant environments | gVisor's Sentry provides actual kernel boundaries |
| Compliance requirements | Defense-in-depth beyond container isolation |

## Migration Path

Users migrating from the old embedded sandbox schema to the new plugin-based schema follow this step-by-step process:

### Step 1: Update Profile Config

Replace the old `sandbox` block with the new format:

**Before (Legacy):**
```yaml
sandbox:
  mode: gvisor
  defaultImage: "alpine:latest"
  network: none
  writable: false
```

**After (Plugin-based):**
```yaml
sandbox:
  provider: gvisor
  config:
    timeout: 30
    network: none
    writable: false
    rootfs: "alpine:latest"
```

### Step 2: Install the Extension

If the provider is not built-in (like `sandbox-docker` or `sandbox-gvisor`), install it:

```bash
xor plugins install sandbox-gvisor
# or include in profile:
extensions:
  sandbox-gvisor:
    autoReload: true
```

### Step 3: Verify Provider Load

```bash
xor --list-sandbox-providers
# Output:
#   local   (built-in, always available)
#   docker  (extension, loaded)
#   gvisor  (extension, loaded)
```

### Step 4: Test Tool Routing

```bash
xor --profile secure-coding "run: echo hello"
# Agent should dispatch bash through the sandbox-gvisor provider
```

### Config Migration Table

| Old Key | New Key | Action |
|---------|---------|--------|
| `sandbox.mode` | `sandbox.provider` | Change value from enum to extension name |
| `sandbox.defaultImage` | `sandbox.config.image` (docker) / `sandbox.config.rootfs` (gvisor) | Move and rename |
| `sandbox.network` | `sandbox.config.network` | Move to config block |
| `sandbox.writable` | `sandbox.config.writable` | Move to config block |
| *(new)* | `sandbox.config.timeout` | Add explicit timeout |
| *(new)* | `sandbox.config.memoryMb` | Optional resource limit |
| *(new)* | `sandbox.config.cpuShares` | Optional resource limit |
| *(new)* | `extensions.<sandbox-name>` | Add extension if not built-in |

### Backward Compatibility

The agent automatically detects the old schema and prints a deprecation warning:

```
WARNING: 'sandbox.mode' is deprecated. Use 'sandbox.provider' instead.
WARNING: 'sandbox.defaultImage' is deprecated. Use 'sandbox.config.image' instead.
```

The agent applies automatic migration at config load time: it converts old-format sandbox keys to new-format keys before processing, so existing profiles continue to work during the transition period.

## References

- [[xor-extension-system]] — Extension framework and subprocess protocol
- [[xor-default-plugins]] — Bundled `sandbox-local` provider
- [[xor-sandbox-integration]] — Legacy embedded gVisor design
- [[xor-profiles]] — Profile schema with sandbox provider selection
- [[xor-tool-system]] — Tool dispatch and execution
- [[xor-ship-system]] — Ship pipeline for extension bundling
