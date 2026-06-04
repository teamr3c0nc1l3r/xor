# Proposal 003: Default Plugins Collection & Plugin-Based Sandbox

**Status:** Draft
**Date:** 2026-06-03
**Author:** AI-assisted
**Relates to:** [[xor-extension-system]], [[xor-profiles]], [[xor-ship-system]], [[xor-tool-system-architecture]], [[xor-sandbox-integration]]

## Motivation

Xor ships with a set of bundled default extensions that provide core agent functionality. These are **not compiled into the agent binary** — they are shipped as source or precompiled binaries alongside the xor installation, and installed on first run or during setup.

This design makes xor modular from day one:

- **Small core binary** — The agent engine is ~15MB standalone. Extensions add functionality on demand.
- **Independent updates** — Extensions can be updated (or replaced) without recompiling xor.
- **User extensibility** — Users can swap any default extension with a custom implementation following the same interface.
- **Ship-time optimization** — `xor ship` compiles only the needed extensions into the final binary.

---

## 1. Architecture Overview

### Plugin Layering

```
┌────────────────────────────────────────────────────────┐
│                    LLM + Agent Loop                      │
│  (xor-llm + xor-agent — always compiled into core)      │
├────────────────────────────────────────────────────────┤
│                    Extension Subprocesses                │
│                                                         │
│  ┌─────────────────┐  ┌──────────────────────────────┐  │
│  │   tool-edit     │  │      tool-bash               │  │
│  │  read, write,   │  │  bash                        │  │
│  │  edit, grep,    │  │  (delegates execution to     │  │
│  │  find, ls       │  │   sandbox provider)          │  │
│  └────────┬────────┘  └──────────┬───────────────────┘  │
│           │                      │                       │
│           ▼                      ▼                       │
│  ┌──────────────────────────────────────────────────┐   │
│  │            Context API Proxy Layer                 │   │
│  │  (Extension SDK sends JSONL requests back to      │   │
│  │   agent for I/O operations)                       │   │
│  └──────────────────────┬───────────────────────────┘   │
│                         │                                │
│                         ▼                                │
│  ┌──────────────────────────────────────────────────┐   │
│  │          Sandbox Provider (selected at runtime)    │   │
│  │                                                    │   │
│  │  ┌───────────────┐  ┌──────────────────────────┐  │   │
│  │  │ sandbox-local  │  │  sandbox-docker (opt)    │  │   │
│  │  │ os/exec direct │  │  docker exec             │  │   │
│  │  └───────────────┘  └──────────────────────────┘  │   │
│  └──────────────────────────────────────────────────┘   │
└────────────────────────────────────────────────────────┘
```

### Key Design Decision: Context API as Proxy

Extensions use the SDK's `Context` API (`ctx.ReadFile`, `ctx.WriteFile`, `ctx.Exec`) for all I/O. These calls **do not do direct filesystem access**. Instead:

1. The SDK serializes the I/O request into a JSONL message and sends it **back to the agent** via the subprocess stdin/stdout channel.
2. The agent receives the request and routes it through the **active sandbox provider**.
3. The sandbox provider executes the operation (locally, in Docker, etc.)
4. Results flow back: sandbox → agent → SDK → extension code.

This indirection means:
- Extensions are **sandbox-unaware** — they use the same Context API regardless of the sandbox provider.
- Extensions **cannot accidentally escape the sandbox** — they have no direct filesystem access.
- The agent controls **all I/O policies** (timeouts, truncation, network restrictions, path allowlists).

```
Extension Process (tool-edit)             Agent Process
┌──────────────────────┐                ┌──────────────────────┐
│ ctx.ReadFile("/x")   │── JSONL ──────▶│ SandboxManager       │
│                      │                │  ┌────────────────┐  │
│                      │                │  │ sandbox-local  │  │
│                      │◀─── result ────│  │ os.ReadFile()  │  │
│ returns file content │                │  └────────────────┘  │
└──────────────────────┘                └──────────────────────┘
```

### Default Plugin List

| Plugin | Tools | Core/Optional | Dependencies |
|--------|-------|---------------|--------------|
| `sandbox-local` | _system provider_ | Core | None |
| `sandbox-docker` | _system provider_ | Optional | Docker CLI or SDK |
| `tool-edit` | read, write, edit, grep, find, ls | Core | sandbox-local (default provider) |
| `tool-bash` | bash | Core | sandbox-local (default provider) |

> **Core** = loaded automatically by the default profile. Users can disable them explicitly.
> **Optional** = available but not loaded unless the profile explicitly enables them.

---

## 2. Sandbox Provider Interface

Both sandbox providers and tool extensions use the same JSONL subprocess protocol. But they register different **capability types** during the handshake.

### Provider Registration

During initialization, an extension declares its type:

```json
// Extension → Agent: Capabilities
{
  "id": "init-1",
  "result": {
    "capabilities": {
      "tools": ["read", "write", "edit", "grep", "find", "ls"],
      "hooks": [],
      "sandbox_provider": null
    }
  }
}
```

A sandbox provider omits `tools` and declares `sandbox_provider`:

```json
// sandbox-local → Agent: Capabilities
{
  "id": "init-1",
  "result": {
    "capabilities": {
      "tools": [],
      "hooks": [],
      "sandbox_provider": {
        "name": "local",
        "version": "1.0.0",
        "features": ["exec", "read_file", "write_file", "glob", "stat"],
        "platforms": ["linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64"]
      }
    }
  }
}
```

### SandboxProvider Interface (inside xor-agent)

The agent maintains an internal `SandboxProvider` interface that translates Context API calls from extensions into the active provider's protocol:

```go
// xor-agent/sandbox/provider.go

type SandboxProvider interface {
    Name() string

    // Exec runs a command and returns output
    Exec(ctx context.Context, req *ExecRequest) (*ExecResponse, error)

    // File I/O operations
    ReadFile(ctx context.Context, path string) (string, error)
    WriteFile(ctx context.Context, path string, content string) error

    // Filesystem operations
    Glob(ctx context.Context, pattern string, opts GlobOptions) ([]string, error)
    Stat(ctx context.Context, path string) (*FileInfo, error)

    // Capabilities
    Capabilities() SandboxCapabilities
}

type ExecRequest struct {
    Command string
    Cwd     string
    Env     map[string]string
    Timeout time.Duration
    Stdin   string
}

type ExecResponse struct {
    Stdout   string
    Stderr   string
    ExitCode int
    Duration time.Duration
}

type SandboxCapabilities struct {
    Isolation Level      // none, container, hypervisor
    NetworkSupported bool
    Rootless        bool
}
```

The agent resolves the provider at startup from the profile:

```yaml
# Profile selects provider
sandbox:
  mode: local           # "local" | "docker" | "gvisor" (future)
```

During tool execution, the agent's **Context API handler** proxies requests:

```go
// xor-agent/extension/context.go

// HandleSystemCall processes a JSONL "system/..." request from an extension.
// These come from ctx.ReadFile, ctx.Exec, etc. in the extension SDK.
func (h *ContextHandler) HandleSystemCall(ctx context.Context, req *SystemCall) (*SystemResult, error) {
    switch req.Method {
    case "system/read_file":
        content, err := h.sandbox.ReadFile(ctx, req.Path)
        return &SystemResult{Content: content}, err

    case "system/exec":
        resp, err := h.sandbox.Exec(ctx, req.ExecRequest)
        return &SystemResult{ExitCode: resp.ExitCode, Stdout: resp.Stdout, Stderr: resp.Stderr}, err

    case "system/write_file":
        err := h.sandbox.WriteFile(ctx, req.Path, req.Content)
        return &SystemResult{}, err
    }
}
```

---

## 3. Plugin Specification: sandbox-local

The **default sandbox provider**. Runs commands on the current machine with no isolation — thin wrapper around `os/exec`.

### Identity

| Field | Value |
|-------|-------|
| **Name** | `sandbox-local` |
| **Package path** | `xor/extensions/sandbox-local/` |
| **Type** | Core |
| **Version** | 1.0.0 |

### Capabilities

```json
{
  "sandbox_provider": {
    "name": "local",
    "version": "1.0.0",
    "features": ["exec", "read_file", "write_file", "glob", "stat"],
    "platforms": ["linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64"]
  }
}
```

### Configuration Schema

```yaml
# sandbox-local config (from profile)
sandbox:
  mode: local
  local:
    shellPath: "/bin/bash"       # shell to use for exec
    envVars: ["PATH", "HOME", "USER"]  # env vars to preserve from host
    preserveEnv: true            # inherit all host env (false = only listed vars)
    envAllowlist: []             # if preserveEnv=false, only these vars pass through
    defaultTimeout: 300          # seconds
    commandPrefix: "set -euo pipefail"  # prepended to every shell command
```

### Tools/Hooks Registered

None. This is a system-level provider, not a tool that the LLM calls directly.

### Dependencies

None. Uses only Go standard library (`os/exec`, `os`, `io`, `path/filepath`).

### Core vs Optional

**Core** — Always loaded. Falls back gracefully if no other sandbox provider is configured.

### Execute Flow

```go
// sandbox-local/internal/exec.go

func (p *LocalProvider) Exec(ctx context.Context, req *ExecRequest) (*ExecResponse, error) {
    cmd := exec.CommandContext(ctx, p.shellPath, "-c", p.buildCommand(req.Command))

    if p.preserveEnv {
        cmd.Env = os.Environ()
    } else {
        cmd.Env = []string{}
        for _, key := range p.envAllowlist {
            if val, ok := os.LookupEnv(key); ok {
                cmd.Env = append(cmd.Env, key+"="+val)
            }
        }
    }
    // Merge per-request env
    for k, v := range req.Env {
        cmd.Env = append(cmd.Env, k+"="+v)
    }

    cmd.Dir = req.Cwd

    var stdout, stderr bytes.Buffer
    cmd.Stdout = &stdout
    cmd.Stderr = &stderr

    start := time.Now()
    err := cmd.Run()
    duration := time.Since(start)

    exitCode := 0
    if err != nil {
        if exiterr, ok := err.(*exec.ExitError); ok {
            exitCode = exiterr.ExitCode()
        } else {
            return nil, fmt.Errorf("exec failed: %w", err)
        }
    }

    // Truncation is handled by the agent, not the provider
    return &ExecResponse{
        Stdout:   stdout.String(),
        Stderr:   stderr.String(),
        ExitCode: exitCode,
        Duration: duration,
    }, nil
}
```

---

## 4. Plugin Specification: sandbox-docker (Future)

Docker-based sandbox provider for container-level isolation. Uses the Docker CLI or Go Docker SDK.

### Identity

| Field | Value |
|-------|-------|
| **Name** | `sandbox-docker` |
| **Package path** | `xor/extensions/sandbox-docker/` |
| **Type** | Optional |
| **Version** | 1.0.0 |

### Capabilities

```json
{
  "sandbox_provider": {
    "name": "docker",
    "version": "1.0.0",
    "features": ["exec", "read_file", "write_file", "glob", "stat"],
    "platforms": ["linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64"]
  }
}
```

### Configuration Schema

```yaml
# sandbox-docker config (from profile)
sandbox:
  mode: docker
  docker:
    image: "alpine:latest"           # container image to use
    autoPull: true                    # pull image if not present
    network: "none"                   # "none" | "host" | "bridge"
    memory: "512m"                    # memory limit (Docker --memory)
    cpu: 1                            # CPU limit (Docker --cpus)
    readOnlyRootfs: true              # --read-only
    tmpfs: ["/tmp"]                   # writable tmpfs mounts
    volumes:                          # bind mounts from host
      - host: "{{.Cwd}}"             #  {{.Cwd}} = session working dir
        container: "/workspace"
        readOnly: false
      - host: "{{.Home}}/.gitconfig"
        container: "/home/user/.gitconfig"
        readOnly: true
    user: "1000:1000"                 # user:group mapping
    removeAfter: true                 # --rm on container exit
    execDriver: "docker"              # "docker" (CLI) | "sdk" (Go Docker SDK)
```

### Tools/Hooks Registered

None. System-level provider.

### Dependencies

- **CLI mode**: `docker` binary in `$PATH`
- **SDK mode**: `github.com/docker/docker` (Go SDK, pulled at build time)
- **Build-time**: `github.com/docker/docker/client`

### Core vs Optional

**Optional** — Only loaded when profile explicitly sets `sandbox.mode: docker`.

### Execute Flow (CLI mode)

```go
// sandbox-docker/internal/exec.go

func (p *DockerProvider) Exec(ctx context.Context, req *ExecRequest) (*ExecResponse, error) {
    containerName := fmt.Sprintf("xor-sandbox-%x", rand.Uint64())

    args := []string{"run", "--rm", "--name", containerName}
    args = append(args, p.buildDockerArgs()...)
    args = append(args, p.image)
    args = append(args, "/bin/sh", "-c", req.Command)

    cmd := exec.CommandContext(ctx, "docker", args...)
    // ... stdio capture same as sandbox-local

    return &ExecResponse{
        Stdout:   stdout.String(),
        Stderr:   stderr.String(),
        ExitCode: exitCode,
        Duration: duration,
    }, nil
}
```

### Execute Flow (SDK mode)

```go
// sandbox-docker/internal/exec_sdk.go

func (p *DockerProvider) Exec(ctx context.Context, req *ExecRequest) (*ExecResponse, error) {
    // Create container with config
    resp, err := p.client.ContainerCreate(ctx, &container.Config{
        Image:      p.image,
        Cmd:        []string{"/bin/sh", "-c", req.Command},
        Tty:        false,
        WorkingDir: req.Cwd,
    }, p.buildHostConfig(), nil, nil, "")

    // Start container
    p.client.ContainerStart(ctx, resp.ID, types.ContainerStartOptions{})

    // Wait for completion
    waitC, errC := p.client.ContainerWait(ctx, resp.ID, container.WaitConditionNotRunning)

    // Read logs
    out, _ := p.client.ContainerLogs(ctx, resp.ID, types.ContainerLogsOptions{
        ShowStdout: true, ShowStderr: true,
    })
    // Parse Docker multiplexed stream → stdout/stderr

    return &ExecResponse{...}, nil
}
```

---

## 5. Plugin Specification: tool-edit

Registers 6 file operations tools: `read`, `write`, `edit`, `grep`, `find`, `ls`. These are the LLM-facing tools for inspecting and modifying source code.

### Identity

| Field | Value |
|-------|-------|
| **Name** | `tool-edit` |
| **Package path** | `xor/extensions/tool-edit/` |
| **Type** | Core |
| **Version** | 1.0.0 |

### Tools Registered

| Tool | Description | JSON Schema |
|------|-------------|-------------|
| `read` | Read file contents | path, offset, limit |
| `write` | Write content to file | path, content |
| `edit` | Edit file with targeted replacements | path, edits[{oldText, newText}] |
| `grep` | Search file contents | pattern, path, glob, ignoreCase, literal, context, limit |
| `find` | Find files by pattern | pattern, path, limit |
| `ls` | List directory contents | path, limit |

**Full schemas** match [[xor-tool-system-architecture]] §4 exactly. The extension registers each tool with the agent during initialization.

### Configuration Schema

```yaml
# tool-edit config (from profile)
extensions:
  tool-edit:
    config:
      # Read tool
      read:
        defaultMaxLines: 2000
        defaultMaxBytes: 51200     # 50KB
        autoResizeImages: true

      # Write tool
      write:
        backupOnOverwrite: true    # create .bak before overwriting

      # Edit tool
      edit:
        maxEditsPerCall: 20
        fuzzyMatch: true           # enable fuzzy matching for oldText

      # Grep tool
      grep:
        defaultLimit: 50
        maxLineLength: 500

      # Find tool
      find:
        defaultLimit: 100

      # Ls tool
      ls:
        defaultLimit: 100
```

### Internal Architecture

tool-edit uses the **Operations Plugin Pattern** from [[xor-tool-system-architecture]] §3. But instead of direct I/O, each operation calls the SDK's `ctx.ReadFile()` / `ctx.WriteFile()` / `ctx.Exec()`, which proxys through the agent's sandbox:

```go
// tool-edit/internal/read.go

func (t *ReadTool) Execute(ctx *api.Context, params map[string]any) (*api.Result, error) {
    path := params["path"].(string)
    offset, _ := params["offset"].(int)
    limit, _ := params["limit"].(int)

    content, err := ctx.ReadFile(path)     // ← proxies through agent's sandbox
    if err != nil {
        return api.ErrorResult(err), nil
    }

    // Apply truncation logic (matches [[xor-tool-system-architecture]] §5)
    truncated := applyTruncation(content, offset, limit, t.config)
    return api.TextResult(truncated.Content), nil
}
```

### Edit Tool: Multi-Edit Diff Engine

The `edit` tool requires special handling — it needs to read the file, apply edits, write back. The EditOperations are:

```go
// tool-edit/internal/edit.go

type EditOperations struct {
    ReadFile  func(ctx *api.Context, path string) (string, error)
    WriteFile func(ctx *api.Context, path string, content string) error
}

func (t *EditTool) Execute(ctx *api.Context, params map[string]any) (*api.Result, error) {
    path := params["path"].(string)
    edits := parseEdits(params["edits"])

    // 1. Read current file (through sandbox)
    content, err := ctx.ReadFile(path)
    if err != nil { return api.ErrorResult(err), nil }

    // 2. Normalize line endings
    lineEnding := detectLineEnding(content)
    normalized := normalizeToLF(content)

    // 3. Apply all edits against the same original (not incrementally)
    editsResult := applyEdits(normalized, edits)

    // 4. Restore original line endings
    finalContent := restoreLineEndings(editsResult.Content, lineEnding)

    // 5. Write back (through sandbox)
    if err := ctx.WriteFile(path, finalContent); err != nil {
        return api.ErrorResult(err), nil
    }

    // 6. Generate diff for display
    unifiedDiff := generateUnifiedPatch(path, content, finalContent, 3)
    return api.TextResult(unifiedDiff), nil
}
```

The multi-edit diff algorithm (from [[xor-tool-system-architecture]] §5):

```go
// All edits are matched against the ORIGINAL content, not accumulated.
// They are applied in reverse position order to avoid offset shifts.
func applyEdits(normalized string, edits []Edit) EditResult {
    // 1. For each edit, try exact match, then fuzzy match
    // 2. If fuzzy match (single char diff, etc.), include UsedFuzzyMatch flag
    // 3. Sort edits by match position, descending
    // 4. Apply each replacement to the normalized content
    // 5. Return final content + diff metadata
}
```

### Dependencies

None beyond xor Extension SDK. The `diff` package uses only Go stdlib (`strings`, `bytes`, `sort`).

### Core vs Optional

**Core** — Loaded by default in all profiles. The default profile includes `tools.builtin: [read, write, edit, grep, find, ls]`.

---

## 6. Plugin Specification: tool-bash

Registers the `bash` tool — shell command execution that delegates to the sandbox provider.

### Identity

| Field | Value |
|-------|-------|
| **Name** | `tool-bash` |
| **Package path** | `xor/extensions/tool-bash/` |
| **Type** | Core |
| **Version** | 1.0.0 |

### Tools Registered

| Tool | Description | JSON Schema |
|------|-------------|-------------|
| `bash` | Execute shell command | command, timeout |

**Schema:**

```json
{
  "name": "bash",
  "description": "Execute a shell command on the sandbox",
  "parameters": {
    "type": "object",
    "properties": {
      "command": {"type": "string", "description": "Shell command to execute"},
      "timeout": {"type": "integer", "description": "Timeout in seconds (optional)"}
    },
    "required": ["command"]
  }
}
```

### Configuration Schema

```yaml
# tool-bash config (from profile)
extensions:
  tool-bash:
    config:
      defaultTimeout: 300             # 5 minutes
      shellPath: "/bin/bash"          # shell executable
      commandPrefix: "set -euo pipefail"  # prepended to every command
      persistentEnv: true             # maintain env var state across calls
      maxOutputBytes: 51200           # 50KB truncation limit
      maxOutputLines: 2000
      outputOverflowMethod: "truncate"  # "truncate" | "spill-to-file"
```

### Execution Flow

```go
// tool-bash/internal/bash.go

func (t *BashTool) Execute(ctx *api.Context, params map[string]any) (*api.Result, error) {
    command := params["command"].(string)
    timeout, _ := params["timeout"].(int)
    if timeout == 0 {
        timeout = t.config.defaultTimeout
    }

    // Build the full command string
    fullCmd := t.config.commandPrefix + "\n" + command

    // Execute via Context API → agent → sandbox provider
    result, err := ctx.Exec(fullCmd, api.ExecOptions{Timeout: timeout})
    if err != nil {
        // Check if it's an exit error vs. a system error
        return api.TextResult(result.Stdout + "\n" + result.Stderr), nil
    }

    // Apply truncation
    truncated := truncateTail(result.Stdout, t.config)

    return &api.Result{
        Content: []api.ContentBlock{
            {Type: "text", Text: truncated.Content},
        },
        Details: map[string]any{
            "exitCode": result.ExitCode,
            "duration": result.Duration,
            "truncated": truncated.Truncated,
        },
    }, nil
}
```

### Output Accumulator

For long-running commands, tool-bash uses an output accumulator (from [[xor-tool-system-architecture]] §5) that keeps a rolling tail in memory and spills to a temp file on overflow:

```go
type OutputAccumulator struct {
    buf          bytes.Buffer
    tempFile     *os.File          // only created if overflowed
    maxBytes     int
    maxLines     int
    truncated    bool
}

func (a *OutputAccumulator) Append(data []byte) {
    a.buf.Write(data)
    if a.buf.Len() > a.maxBytes {
        a.spillToTempFile()
    }
}

func (a *OutputAccumulator) Snapshot() OutputSnapshot {
    // Returns the last N bytes/lines from rolling buffer
}
```

### Dependencies

None beyond xor Extension SDK.

### Core vs Optional

**Core** — Loaded by default in all profiles. The default profile includes `tools.builtin: [bash]`.

---

## 7. Extension SDK Changes: The Context Proxy

The existing Extension SDK (from [[xor-extension-system]]) needs a critical addition: the `Context` API must proxy I/O through the agent instead of doing it directly.

### SDK Context Changes

```go
// xor/extension/sdk.go (updated)

type Context struct {
    // Internal pipe for communicating back to the agent
    conn *jsonl.Connection

    // Cached config from profile
    config map[string]any
}

// Exec sends an exec request to the agent, which routes it through the sandbox.
func (ctx *Context) Exec(command string, opts ...ExecOption) (*ExecResult, error) {
    req := &SystemCall{
        ID:     nextID(),
        Method: "system/exec",
        Params: map[string]any{
            "command": command,
            "timeout": resolveTimeout(opts),
            "env":     resolveEnv(opts),
        },
    }
    resp, err := ctx.conn.SendRequest(req)
    if err != nil {
        return nil, err
    }
    return parseExecResponse(resp), nil
}

// ReadFile sends a read request to the agent (sandbox-aware).
func (ctx *Context) ReadFile(path string) (string, error) {
    req := &SystemCall{
        ID:     nextID(),
        Method: "system/read_file",
        Params: map[string]any{"path": path},
    }
    resp, err := ctx.conn.SendRequest(req)
    if err != nil {
        return "", err
    }
    return resp.Content, nil
}

// WriteFile sends a write request to the agent (sandbox-aware).
func (ctx *Context) WriteFile(path string, content string) error {
    req := &SystemCall{
        ID:     nextID(),
        Method: "system/write_file",
        Params: map[string]any{"path": path, "content": content},
    }
    _, err := ctx.conn.SendRequest(req)
    return err
}

// Log remains local — no sandbox needed for logging.
func (ctx *Context) Log(format string, args ...any) {
    fmt.Fprintf(os.Stderr, "[extension] "+format+"\n", args...)
}

// Progress sends a progress update to the agent.
func (ctx *Context) Progress(percent int, message string) {
    req := &SystemCall{
        ID:     nextID(),
        Method: "system/progress",
        Params: map[string]any{"percent": percent, "message": message},
    }
    ctx.conn.SendNotification(req)
}

// Config returns the extension configuration from the profile.
func (ctx *Context) Config() map[string]any {
    return ctx.config
}
```

### System Call Protocol

The Context API sends system calls over the **same JSONL connection** as tool invocations, but with a different method namespace:

```
Extension sends:     {"id":"sys-1","method":"system/exec","params":{...}}
Agent responds:      {"id":"sys-1","result":{"stdout":"...","stderr":"...","exitCode":0}}

Extension sends:     {"id":"sys-2","method":"system/read_file","params":{"path":"/foo"}}
Agent responds:      {"id":"sys-2","result":{"content":"..."}}
```

Supported system methods:

| Method | Params | Result | Description |
|--------|--------|--------|-------------|
| `system/exec` | command, timeout, env, cwd | stdout, stderr, exitCode, duration | Execute shell command |
| `system/read_file` | path | content | Read file |
| `system/write_file` | path, content | ok | Write file |
| `system/glob` | pattern, cwd, limit | paths[] | Glob files |
| `system/stat` | path | name, size, modTime, isDir | File stat |
| `system/progress` | percent, message | ok | Progress notification |

### Agent-Side Handler

```go
// xor-agent/extension/handler.go

func (h *ExtensionManager) handleSystemCall(msg *jsonl.Message) (*jsonl.Message, error) {
    params := msg.Params.(map[string]any)
    ctx := context.Background()

    switch msg.Method {
    case "system/exec":
        result, err := h.sandbox.Exec(ctx, &ExecRequest{
            Command: params["command"].(string),
            Timeout: timeoutFromParams(params),
            Env:     envFromParams(params),
        })
        return jsonl.Result(msg.ID, result), err

    case "system/read_file":
        content, err := h.sandbox.ReadFile(ctx, params["path"].(string))
        return jsonl.Result(msg.ID, map[string]any{"content": content}), err

    case "system/write_file":
        err := h.sandbox.WriteFile(ctx, params["path"].(string), params["content"].(string))
        return jsonl.Result(msg.ID, map[string]any{"ok": true}), err

    // ... etc
    }
}
```

---

## 8. Installation & Discovery Mechanism

### Directory Layout

Default plugins are shipped with xor but live on disk as precompiled binaries (or source) alongside the xor binary:

```
/usr/local/bin/xor                       # xor binary (if system-installed)
/usr/local/share/xor/
└── extensions/
    ├── sandbox-local/                   # bundled, always present
    │   └── xor-extension-sandbox-local  # compiled binary
    ├── tool-edit/
    │   └── xor-extension-tool-edit      # compiled binary
    └── tool-bash/
        └── xor-extension-tool-bash      # compiled binary

~/.xor/                                  # user data dir
└── extensions/                          # user-installed extensions
    └── sandbox-docker/                   # installed on demand
        ├── manifest.yaml
        └── xor-extension-sandbox-docker
```

### Discovery: The Registry Extension

The `xor registry` subcommand discovers available extensions:

```yaml
# ~/.xor/extensions.yaml (auto-generated, managed by xor)
# System extensions (bundled with xor)
system_extensions:
  - name: sandbox-local
    path: /usr/local/share/xor/extensions/sandbox-local/
    version: 1.0.0
    type: sandbox_provider
    core: true
  - name: tool-edit
    path: /usr/local/share/xor/extensions/tool-edit/
    version: 1.0.0
    type: tool
    core: true
  - name: tool-bash
    path: /usr/local/share/xor/extensions/tool-bash/
    version: 1.0.0
    type: tool
    core: true

# User extensions (installed on demand)
user_extensions:
  - name: sandbox-docker
    path: ~/.xor/extensions/sandbox-docker/
    version: 1.0.0
    type: sandbox_provider
    core: false
```

The registry is built on first run by scanning `share/xor/extensions/` and `~/.xor/extensions/`.

### First-Run Setup

```
xor (first run)
├── Detect: no registry file found
├── Scan: /usr/local/share/xor/extensions/ (system extensions)
├── Verify: each extension binary is executable
├── Build: ~/.xor/extensions.yaml registry
├── Verify: default profile references core extensions
└── Ready: start interactive session
```

### First-Run Setup (Homebrew / Source Install)

When xor is built from source or installed via package manager:

```
make install
├── Build: go build -o /usr/local/bin/xor ./cmd/xor
├── Build: go build -o /usr/local/share/xor/extensions/sandbox-local/xor-extension-sandbox-local ./extensions/sandbox-local/
├── Build: go build -o /usr/local/share/xor/extensions/tool-edit/xor-extension-tool-edit ./extensions/tool-edit/
├── Build: go build -o /usr/local/share/xor/extensions/tool-bash/xor-extension-tool-bash ./extensions/tool-bash/
└── Install: cp -r extensions/* /usr/local/share/xor/extensions/
```

### Installing Optional Extensions

```bash
# Install sandbox-docker from bundled source
xor extension install sandbox-docker

# Or from a remote source
xor extension install github.com/user/xor-extension-custom

# List available (not yet installed) extensions
xor extension search
```

Install flow:

```
xor extension install sandbox-docker
├── Locate: extensions/sandbox-docker/ in xor source tree
├── Compile: go build -o ~/.xor/extensions/sandbox-docker/xor-extension-sandbox-docker ./extensions/sandbox-docker/
├── Register: add to ~/.xor/extensions.yaml
├── Verify: run sandbox-docker --version
└── Done: "sandbox-docker installed. Enable it in profile: sandbox.mode: docker"
```

### Updates

```bash
# Update all default extensions
xor upgrade
```

Update flow:

```
xor upgrade
├── Check: xor version (binary)
├── For each default extension (from xor source):
│   ├── Compare: installed version vs. bundled version
│   ├── If outdated: recompile from bundled source
│   └── Update: registry entry
├── For optional extensions from remote:
│   ├── Pull: git clone / go install
│   ├── Recompile
│   └── Update registry
├── Check: profile compatibility
└── Done: "xor and extensions updated"
```

### Ship Mode

When `xor ship` creates a standalone binary, it embeds the selected extensions **as compiled binaries** via `//go:embed`:

```
xor ship --profile secure-coding --target linux/amd64
├── Resolve profile: secure-coding.yaml
├── Select extensions referenced in profile:
│   ├── sandbox-local (core, always)
│   ├── tool-edit (core, always)
│   └── tool-bash (core, always)
│   (sandbox-docker not in profile, skipped)
├── Compile extensions (if not already):
│   ├── go build -o <tmp>/embeds/sandbox-local ./extensions/sandbox-local/
│   ├── go build -o <tmp>/embeds/tool-edit ./extensions/tool-edit/
│   └── go build -o <tmp>/embeds/tool-bash ./extensions/tool-bash/
├── Generate embed source (embed_extensions.go)
├── Build target binary:
│   go build -o ./dist/xor-linux-amd64 ./cmd/ship/
└── Binary is self-contained with all extension binaries embedded.
```

At runtime on the target machine, the ship binary extracts extensions to a temp cache on first run:

```go
// embedded extension extraction (in xor-agent startup)

func (m *ExtensionManager) extractEmbeddedExtensions() error {
    for name, data := range embeddedExtensions {
        cachePath := filepath.Join(m.cacheDir, "extensions", name)
        if _, err := os.Stat(cachePath); err == nil {
            continue // already extracted
        }
        os.MkdirAll(filepath.Dir(cachePath), 0755)
        if err := os.WriteFile(cachePath, data, 0755); err != nil {
            return fmt.Errorf("extract extension %s: %w", name, err)
        }
    }
    return nil
}
```

---

## 9. Profile Integration

### Default Profile (Built-in)

```yaml
# Embedded in xor binary as the default profile
name: default
description: "Default Xor agent profile"

provider:
  name: anthropic
  model: claude-sonnet-4
  thinking: medium

sandbox:
  mode: local                      # ← selects sandbox-local provider

tools:
  extensions:                      # ← which tool extensions to load
    - tool-edit                    #   read, write, edit, grep, find, ls
    - tool-bash                    #   bash
  sandboxed:                       # ← tools that go through sandbox
    - bash

extensions:                        # ← all extension configs
  tool-edit:
    config:
      read:
        defaultMaxLines: 2000
      edit:
        fuzzyMatch: true
  tool-bash:
    config:
      defaultTimeout: 300
      commandPrefix: "set -euo pipefail"

session:
  autoSave: true
  dir: "~/.xor/sessions"
```

### Profile with Docker Sandbox

```yaml
# ~/.xor/profiles/isolated.yaml
name: isolated
extends: default

sandbox:
  mode: docker                     # ← selects sandbox-docker provider
  docker:
    image: "alpine:latest"
    network: "none"
    readOnlyRootfs: true

tools:
  sandboxed:                       # ← both bash AND file ops sandboxed
    - bash
    - read
    - write
    - edit

extensions:
  sandbox-docker:                  # ← config for optional provider
    version: ">=1.0.0"
  tool-edit:
    config: {}                     # inherits tool-edit config from default
```

### Minimal Profile (Read-Only)

```yaml
# ~/.xor/profiles/readonly.yaml
name: readonly
description: "Read-only code review — no mutation"

sandbox:
  mode: local

tools:
  extensions:                      # ← load only read-only tools
    - tool-edit                    #   but only some tools are allowed below
  deny: [write, edit, bash]        # ← explicit deny-list

extensions:
  tool-edit:
    config:
      write:
        enabled: false             # extension-level disable
```

### Extension Loading Logic

```go
// xor-agent/agent.go

func (a *Agent) loadExtensions(profile *Profile) error {
    for _, extName := range profile.Tools.Extensions {
        ext, ok := a.registry.Lookup(extName)
        if !ok {
            return fmt.Errorf("extension %s not found", extName)
        }

        // Start the extension subprocess
        proc, err := a.extensionManager.Start(ext)
        if err != nil {
            return fmt.Errorf("start extension %s: %w", extName, err)
        }

        // Register the tools it provides
        for _, tool := range proc.Capabilities.Tools {
            a.tools[tool.Name] = tool
        }
    }

    // Load sandbox provider
    sandboxExt := a.registry.LookupProvider(profile.Sandbox.Mode)
    if sandboxExt != nil {
        proc, err := a.extensionManager.Start(sandboxExt)
        if err != nil {
            return fmt.Errorf("start sandbox %s: %w", profile.Sandbox.Mode, err)
        }
        a.sandbox = proc.AsSandboxProvider()
    }

    return nil
}
```

---

## 10. Extension Manager Changes

The existing ExtensionManager (from [[xor-extension-system]]) needs enhancements for the system-call proxy and sandbox provider registry.

```go
// xor-agent/extension/manager.go (updated)

type ExtensionManager struct {
    mu           sync.RWMutex
    managed      map[string]*ManagedExtension
    sandbox      SandboxProvider          // active sandbox provider
    registry     *ExtensionRegistry       // discovered extensions
    syscallMux   *SystemCallMux           // routes system/* calls

    cacheDir     string                   // ~/.xor/cache
}

type ExtensionRegistry struct {
    systemPaths  []string                 // e.g., /usr/local/share/xor/extensions/
    userPath     string                   // ~/.xor/extensions/
    providers    map[string]ExtensionRef  // sandbox providers by mode name
    tools        map[string]ExtensionRef  // tool extensions by name
}

type ManagedExtension struct {
    Name    string
    Source  string                // path to extension directory or binary
    Cmd     *exec.Cmd
    Client  *jsonl.Client         // JSONL connection to the subprocess
    Caps    Capabilities          // tools, hooks, sandbox_provider from handshake
}

// Start launchs an extension subprocess and performs handshake
func (m *ExtensionManager) Start(ref ExtensionRef) (*ManagedExtension, error) {
    if ref.Type == "sandbox_provider" {
        return nil, fmt.Errorf("use SetSandboxProvider for sandbox providers")
    }
    return m.startSubprocess(ref)
}

// SetSandboxProvider starts a sandbox provider extension and sets it active
func (m *ExtensionManager) SetSandboxProvider(mode string) error {
    ref, ok := m.registry.providers[mode]
    if !ok {
        return fmt.Errorf("no sandbox provider for mode %q", mode)
    }
    ext, err := m.startSubprocess(ref)
    if err != nil {
        return err
    }
    m.sandbox = newSandboxAdapter(ext)
    return nil
}

// startSubprocess handles the common lifecycle
func (m *ExtensionManager) startSubprocess(ref ExtensionRef) (*ManagedExtension, error) {
    cmd := exec.Command(ref.BinaryPath)

    // Create JSONL connection on stdin/stdout
    client := jsonl.NewClient(cmd)

    // Start subprocess
    if err := cmd.Start(); err != nil {
        return nil, err
    }

    // Perform handshake
    res, err := client.SendRequest(&jsonl.Message{
        ID: "init", Method: "initialize",
        Params: map[string]any{
            "protocolVersion": "2026-06-03",
            "config":          ref.Config,          // extension config from profile
        },
    })
    if err != nil {
        cmd.Process.Kill()
        return nil, err
    }

    ext := &ManagedExtension{
        Name:   ref.Name,
        Source: ref.SourcePath,
        Cmd:    cmd,
        Client: client,
        Caps:   parseCapabilities(res),
    }

    m.managed[ref.Name] = ext
    return ext, nil
}
```

### Sandbox Adapter

Converts a sandbox-provider extension into the SandboxProvider interface:

```go
// xor-agent/extension/sandbox_adapter.go

type sandboxAdapter struct {
    ext  *ManagedExtension
}

func newSandboxAdapter(ext *ManagedExtension) SandboxProvider {
    return &sandboxAdapter{ext: ext}
}

func (a *sandboxAdapter) Exec(ctx context.Context, req *ExecRequest) (*ExecResponse, error) {
    resp, err := a.ext.Client.SendRequest(&jsonl.Message{
        ID:     nextID(),
        Method: "sandbox/exec",
        Params: req,
    })
    if err != nil {
        return nil, err
    }
    // Parse response into ExecResponse
    return parseExecResponse(resp), nil
}

// ReadFile, WriteFile, Glob, Stat — same pattern
```

The sandbox adapter talks to the extension using `sandbox/*` methods (sandbox-internal protocol), while tool extensions use `system/*` methods (proxied through the agent to the sandbox).

---

## 11. Implementation Plan

### Phase 1: Foundation

1. **Update Extension SDK** — Add the Context proxy (`ctx.ReadFile`, `ctx.Exec`, etc. send JSONL system calls)
2. **Add SystemCall handler** — In the agent's extension manager, handle `system/*` requests by routing through the sandbox
3. **Define SandboxProvider interface** — In xor-agent/sandbox/provider.go
4. **Build sandbox-local** — The default sandbox provider as an extension

### Phase 2: Tool Extensions

5. **Build tool-edit** — Package the 6 file tools as an extension using the Operations Plugin Pattern
6. **Build tool-bash** — Package the bash tool as an extension with output accumulator

### Phase 3: Discovery & Installation

7. **Build ExtensionRegistry** — Directory scanning, registry file generation
8. **First-run setup** — Auto-detect default extensions, build registry
9. **xor extension install** — CLI subcommand for managing optional extensions
10. **xor upgrade** — Update default extensions from bundled sources

### Phase 4: Ship Mode

11. **Embed extensions** — `xor ship` compiles and embeds extension binaries via `//go:embed`
12. **Runtime extraction** — Extract embedded binaries to cache on first run

### Phase 5: Optional

13. **sandbox-docker** — Docker-based sandbox provider (CLI mode first, SDK mode second)
14. **Hot reload** — Rebuild extensions on source change during development

### File Tree After Implementation

```
xor/
├── cmd/
│   └── xor/                    # CLI entry point
│       └── main.go
├── xor-llm/
│   └── ...                     # LLM library (unchanged)
├── xor-agent/
│   ├── agent.go                # Agent loop
│   ├── extension/
│   │   ├── manager.go          # ExtensionManager (start, stop, reload)
│   │   ├── handler.go          # SystemCall handler (routes to sandbox)
│   │   ├── registry.go         # ExtensionRegistry (discovery)
│   │   └── sandbox_adapter.go  # SandboxProvider → extension adapter
│   ├── sandbox/
│   │   └── provider.go         # SandboxProvider interface
│   └── tool/
│       ├── tool.go             # Tool interface
│       └── mutation.go         # File mutation queue
├── xor-cli/
│   ├── main.go
│   ├── extension_cmd.go        # xor extension install/list/remove/update
│   └── upgrade_cmd.go          # xor upgrade
├── extensions/                 # ← Default plugins live here
│   ├── sdk/
│   │   ├── go.mod
│   │   └── sdk.go              # Extension SDK (Context, Serve, Tool, Hook types)
│   ├── sandbox-local/
│   │   ├── go.mod
│   │   ├── main.go             # Entry point
│   │   ├── internal/
│   │   │   ├── exec.go         # Exec via os/exec
│   │   │   └── filesystem.go   # ReadFile, WriteFile, Glob, Stat
│   │   └── manifest.yaml       # Extension metadata
│   ├── tool-edit/
│   │   ├── go.mod
│   │   ├── main.go             # Entry point — registers 6 tools
│   │   ├── internal/
│   │   │   ├── read.go
│   │   │   ├── write.go
│   │   │   ├── edit.go         # Multi-edit diff engine
│   │   │   ├── grep.go
│   │   │   ├── find.go
│   │   │   ├── ls.go
│   │   │   └── truncation.go   # Shared truncation logic
│   │   └── manifest.yaml
│   ├── tool-bash/
│   │   ├── go.mod
│   │   ├── main.go             # Entry point — registers bash tool
│   │   ├── internal/
│   │   │   ├── bash.go
│   │   │   ├── accumulator.go  # Output accumulator
│   │   │   └── truncation.go
│   │   └── manifest.yaml
│   └── sandbox-docker/         # Future
│       ├── go.mod
│       ├── main.go
│       ├── internal/
│       │   ├── exec.go         # Docker CLI mode
│       │   ├── exec_sdk.go     # Docker SDK mode (optional)
│       │   └── filesystem.go
│       └── manifest.yaml
├── go.work
└── Makefile
```

---

## 12. Migration Path

### From Compile-Time Tools to Extension-Based Tools

The existing architecture ([[proposal 001]]) compiles 7 built-in tools directly into `xor-agent`. The default plugins proposal restructures them as extensions. Migration path:

1. **Phase 0 (current state):** Tools are compiled-in Go functions in `xor-agent/tools/`
2. **Phase 1:** Implement the Extension SDK with Context proxy system. Implement `sandbox-local` as a compiled-in provider (baked into the agent, no subprocess overhead).
3. **Phase 2:** Extract tools into `/extensions/tool-edit/` and `/extensions/tool-bash/`. Agent loads them as subprocesses. Old compiled-in code is deleted.
4. **Phase 3:** The sandbox-local provider is also extracted into an extension. The agent has zero compiled-in tools or providers — everything is a loaded extension.

This phased approach ensures the agent is always functional while moving toward the modular architecture.

### Backward Compatibility

- Extension manifest files include a `provides` field listing which tools they offer, so existing profile YAMLs (`tools.builtin: [read, write]`) can be auto-mapped to the correct extension.
- `xor migrate-profile` rewrites old-style profiles to new extension-based syntax.
- For the duration of the transition, a polyfill in xor-agent maps `tools.builtin` entries to their corresponding extensions.

---

## 13. Design Rationale

### Why subprocess extensions and not compiled-in tools?

| Factor | Subprocess (this design) | Compiled-in |
|--------|------------------------|-------------|
| Core binary size | ~15MB (agent only) | ~25MB (agent + tools) |
| Update granularity | Per-extension | Whole binary |
| User custom tools | Drop-in replacements | Fork needed |
| Sandbox enforcement | Runtime proxy + injection | Same-process trust |
| Cold start latency | +50-100ms per extension | None |
| Inter-process latency | ~1ms per system call | None |
| Debugging complexity | Higher (2 processes) | Lower |

**Decision:** Subprocess for modularity. The latency is negligible (100ms startup, ~1ms per system call) compared to LLM call latency (seconds).

### Why proxy I/O through the agent instead of direct?

If extensions did direct I/O (via `os/exec`, `os.Open`), they would:

1. Bypass the sandbox entirely — no isolation possible
2. Bypass agent policies (timeouts, path allowlists, truncation)
3. Bypass security restrictions (network policies, env filters)

The Context proxy ensures all I/O is subject to agent-level policies. Extensions can't "escape" because they have no independent I/O capability.

### Why not use the sandbox as an Operations implementation?

The [[xor-tool-system-architecture]] describes an "Operations Plugin Pattern" where each tool has a pluggable I/O interface. The Context proxy is a generalization of this:

```
Old pattern: Tool → Operations interface → LocalOps / SandboxOps
New pattern: Tool → ctx.ReadFile() → JSONL → Agent → SandboxProvider
```

The new pattern achieves the same goal (swappable I/O backend) but extends to subprocess boundaries. The Operations interface is now internal to the agent rather than to each tool.

---

## References

- [[xor-extension-system]] — Extension protocol and lifecycle
- [[xor-profiles]] — Profile configuration and inheritance
- [[xor-ship-system]] — Binary production pipeline
- [[xor-tool-system-architecture]] — Tool types, schemas, Operations pattern
- [[xor-sandbox-integration]] — gVisor sandbox (future competitor to sandbox-docker)
- [[proposal-001]] — Original three-layer architecture proposal
