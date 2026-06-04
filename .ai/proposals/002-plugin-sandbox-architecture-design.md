# Proposal 002: Plugin-Based Sandbox Architecture

**Status:** Draft
**Date:** 2026-06-03
**Author:** AI-assisted (gap analysis from existing specs)
**Supersedes:** [xor-sandbox-integration](../concepts/xor-sandbox-integration.md) (embedded sandbox model)
**Related:** [xor-extension-system](../concepts/xor-extension-system.md), [xor-profiles](../concepts/xor-profiles.md), [xor-ship-system](../concepts/xor-ship-system.md), [xor-tool-system-architecture](../concepts/xor-tool-system-architecture.md)

---

## Table of Contents

1. [Motivation](#1-motivation)
2. [Architecture Overview](#2-architecture-overview)
3. [New Extension Type: `SandboxProvider`](#3-new-extension-type-sandboxprovider)
4. [Agent Dispatch for Sandboxed Tool Calls](#4-agent-dispatch-for-sandboxed-tool-calls)
5. [New Profile YAML Schema for Sandbox](#5-new-profile-yaml-schema-for-sandbox)
6. [The "local" Default Sandbox Provider](#6-the-local-default-sandbox-provider)
7. [Docker and gVisor Sandbox Providers](#7-docker-and-gvisor-sandbox-providers)
8. [Migration Path from Embedded Sandbox](#8-migration-path-from-embedded-sandbox)
9. [Ship System: Bundling Sandbox Provider Extensions](#9-ship-system-bundling-sandbox-provider-extensions)
10. [Edge Cases and Failure Modes](#10-edge-cases-and-failure-modes)
11. [Implementation Phases](#11-implementation-phases)

---

## 1. Motivation

### What's Wrong With the Current Design

The existing sandbox architecture (documented in [[xor-sandbox-integration]]) has three core problems:

1. **Tight coupling to gVisor.** The `SandboxManager` struct directly imports `go-containerregistry`, builds OCI bundles, and spawns `runsc`. Adding a new sandbox backend (Docker, Firecracker, SSH remote execution) requires modifying core agent code.

2. **`Sandbox` is a top-level profile concept.** The profile YAML has `sandbox.mode`, `sandbox.defaultImage`, `sandbox.network` as first-class fields. Every new backend adds more fields, bloating the profile schema and creating combinatorial complexity (does `network: host` apply to gVisor? To Docker? To all backends?).

3. **Binary bloat from embedded runsc.** The `//go:embed runsc-linux-amd64` pattern embeds ~30 MB of gVisor binary even for users who only need Docker or simple `exec`. Users who don't need sandboxing at all pay the cost anyway.

4. **No runtime selection.** You cannot switch from gVisor to Docker at session start without rebuilding the binary. The sandbox backend is compile-time decided.

### Design Goals

| Goal | Description |
|------|-------------|
| **Pluggable backends** | Sandbox providers are extensions (subprocess JSONL). Core agent has zero sandbox logic. |
| **Profile-driven selection** | The profile selects a provider by name. Provider-specific config is nested, not top-level. |
| **Zero-cost for unused** | Ship binary only bundles the sandbox providers the profile actually uses. |
| **Backend parity with tool ops** | The Operations Plugin Pattern (from [[xor-tool-system-architecture]]) works naturally with any sandbox provider. |
| **Lazy provider selection** | Providers register capabilities. The agent picks the best match at runtime if the profile specifies "auto." |

---

## 2. Architecture Overview

```
┌──────────────────────────────────────────────────────────────┐
│                      xor-agent Process                        │
│                                                                │
│  ┌──────────────┐    ┌────────────────────────────────────┐   │
│  │ Profile       │    │  Extension Manager                  │   │
│  │ sandbox:      │    │  ┌──────────┐ ┌──────────────────┐ │   │
│  │   provider:   │───▶│  │ tool     │ │ sandbox_provider │ │   │
│  │   "local"     │    │  │ ext 1    │ │ ext "local"      │ │   │
│  │   config: {}  │    │  ├──────────┤ ├──────────────────┤ │   │
│  └──────┬───────┘    │  │ hook     │ │ sandbox_provider │ │   │
│         │            │  │ ext 2    │ │ ext "gvisor"     │ │   │
│         ▼            │  └──────────┘ └──────────────────┘ │   │
│  ┌────────────────┐  └────────────────────────────────────┘   │
│  │ Sandbox Router  │          ▲                                │
│  │ selects provider│          │ subprocess JSONL               │
│  │ per tool call   │          │                                │
│  └───────┬────────┘                                           │
│          │                                                     │
│          │ tool execution gate                                  │
│          ▼                                                     │
│  ┌────────────────────────────────────────────────────┐       │
│  │ Tool System                                          │       │
│  │ read, write, edit, bash, grep, find, ls              │       │
│  │ Each: Operations Interface → routed to ops adapter    │       │
│  │ that delegates to sandbox provider                    │       │
│  └────────────────────────────────────────────────────┘       │
└──────────────────────────────────────────────────────────────┘
         │
         │ subprocess JSONL                 ┌──────────────────────┐
         ├─────────────────────────────────▶│ extension "local"    │
         │                                   │ type: SandboxProvider│
         │                                   │ capabilities:        │
         │                                   │   isolation: process │
         │                                   │   os: [linux,darwin, │
         │                                   │        windows]      │
         │                                   │   features: [exec,   │
         │                                   │     pipe, signals]   │
         │                                   └──────────────────────┘
         │
         │ subprocess JSONL                 ┌──────────────────────┐
         ├─────────────────────────────────▶│ extension "gvisor"   │
         │                                   │ type: SandboxProvider│
         │                                   │ capabilities:        │
         │                                   │   isolation: os-level│
         │                                   │   os: [linux]        │
         │                                   │   features: [exec,   │
         │                                   │     network, mounts, │
         │                                   │     overlayfs]       │
         │                                   └──────────────────────┘
```

### Key Concepts

- **Sandbox Provider Extension** — A subprocess (Go binary) that registers as `type: SandboxProvider` during handshake. It exposes methods like `sandbox/exec`, `sandbox/create`, `sandbox/destroy`.
- **Sandbox Router** — A lightweight core component that maintains a registry of available sandbox providers and routes tool calls to the active one based on profile config + capability matching.
- **Operations Adapter** — For each tool (bash, read, write, etc.), an adapter that translates the tool's operations interface (e.g., `BashOperations.Exec()`) into sandbox provider calls. When no sandboxing is needed, the adapter passes through to the local filesystem directly.

---

## 3. New Extension Type: `SandboxProvider`

### 3.1 Extension Type Enumeration

The extension system gains a new type in its capability registration:

```go
// In xor-agent/extension/types.go — current types plus new
type ExtensionType string

const (
    TypeTool           ExtensionType = "tool"
    TypeHook           ExtensionType = "hook"
    TypeCommand        ExtensionType = "command"
    TypeRender         ExtensionType = "render"
    TypeSandboxProvider ExtensionType = "sandbox_provider"  // NEW
)
```

### 3.2 Capability Registration

During the `initialize` handshake, a SandboxProvider extension sends its capabilities:

```json
// Extension → Agent: Capabilities (handshake response)
{
  "id": "init-1",
  "result": {
    "capabilities": {
      "sandbox_provider": {           // ← new capability block
        "name": "local",
        "version": "1.0.0",
        "description": "Direct process execution sandbox (no container isolation)",
        "methods": [
          "sandbox/exec",
          "sandbox/create",
          "sandbox/destroy",
          "sandbox/write-file",
          "sandbox/read-file",
          "sandbox/stat"
        ],
        "features": {
          "isolation": "process",      // "none" | "process" | "os-level" | "hardware"
          "os": ["linux", "darwin", "windows"],
          "arch": ["amd64", "arm64"],
          "network_modes": ["host", "none"],
          "rootless": true,
          "filesystem_isolation": false,
          "image_required": false,
          "max_command_length": 131072,
          "max_output_bytes": 10485760,
          "supports_signals": true,
          "supports_timeout": true,
          "supports_env_isolation": true,
          "supports_overlayfs": false,
          "supports_mounts": false
        },
        "config_schema": {             // JSON Schema for provider-specific config
          "type": "object",
          "properties": {
            "shellPath": {
              "type": "string",
              "default": "/bin/sh"
            },
            "commandPrefix": {
              "type": "string",
              "default": "set -e"
            },
            "env": {
              "type": "object",
              "additionalProperties": {"type": "string"},
              "description": "Environment variables to set for every execution"
            }
          }
        }
      }
    }
  }
}
```

### 3.3 Protobuf / Schema Definition

For strict API contracts, the capability and method schemas are also defined as protobuf (for internal use) and JSON Schema (for extension SDK consumption):

```protobuf
// xor/extension/api/sandbox.proto
syntax = "proto3";
package xor.extension.v1;

// --- Capability Declaration ---

message SandboxProviderCapability {
  string name = 1;
  string version = 2;
  string description = 3;
  repeated string methods = 4;         // e.g., ["sandbox/exec", "sandbox/create"]
  SandboxFeatures features = 5;
  google.protobuf.Struct config_schema = 6;  // JSON Schema for extension config
}

message SandboxFeatures {
  string isolation = 1;                // "none" | "process" | "os-level" | "hardware"
  repeated string os = 2;              // ["linux"], ["linux", "darwin"]
  repeated string arch = 3;            // ["amd64"], ["amd64", "arm64"]
  repeated string network_modes = 4;   // ["none", "host", "sandbox"]
  bool rootless = 5;
  bool filesystem_isolation = 6;
  bool image_required = 7;
  uint32 max_command_length = 8;
  uint32 max_output_bytes = 9;
  bool supports_signals = 10;
  bool supports_timeout = 11;
  bool supports_env_isolation = 12;
  bool supports_overlayfs = 13;
  bool supports_mounts = 14;
  bool supports_pull_image = 15;       // can pull OCI images on demand
  uint32 max_concurrent_sandboxes = 16; // 0 = unlimited
}

// --- Method Calls ---

message SandboxExecRequest {
  string command = 1;
  repeated string args = 2;
  string working_dir = 3;
  map<string, string> env = 4;
  uint32 timeout_seconds = 5;
  string sandbox_id = 6;               // empty = create ephemeral
  bool stream = 7;                     // request streaming output
}

message SandboxExecResponse {
  string stdout = 1;
  string stderr = 2;
  int32 exit_code = 3;
  bool truncated = 4;
  uint64 duration_ms = 5;
}

message SandboxCreateRequest {
  string image = 1;                    // OCI image reference (optional)
  map<string, string> config = 2;      // provider-specific creation config
  repeated Mount mounts = 3;
  string network = 4;                  // "none" | "host" | "sandbox"
}

message Mount {
  string type = 1;                     // "bind" | "tmpfs" | "volume"
  string source = 2;                   // host path for bind
  string destination = 3;              // container path
  bool read_only = 4;
}

message SandboxCreateResponse {
  string sandbox_id = 1;
  bool ready = 2;
}

message SandboxDestroyRequest {
  string sandbox_id = 1;
}

message SandboxDestroyResponse {
  bool success = 1;
}

message SandboxWriteFileRequest {
  string sandbox_id = 1;
  string path = 2;
  bytes content = 3;
}

message SandboxReadFileRequest {
  string sandbox_id = 1;
  string path = 2;
  uint32 offset = 3;
  uint32 limit = 4;
}

message SandboxReadFileResponse {
  bytes content = 1;
  uint64 total_size = 2;
  bool truncated = 3;
}

message SandboxStatRequest {
  string sandbox_id = 1;
  string path = 2;
}

message SandboxStatResponse {
  bool exists = 1;
  bool is_dir = 2;
  uint64 size = 3;
  uint32 mode = 4;
  int64 mod_time_unix = 5;
}

message SandboxError {
  string code = 1;                     // "TIMEOUT", "OOM", "COMMAND_NOT_FOUND", etc.
  string message = 2;
}
```

### 3.4 Extension SDK for Sandbox Providers

The Go SDK provides a base for writing sandbox providers:

```go
// xor/extension/api/sandbox_sdk.go
package api

// SandboxProvider is the interface sandbox provider extensions implement.
// The SDK handles JSONL protocol + capability registration automatically.
type SandboxProvider struct {
    Name         string
    Version      string
    Description  string
    Features     SandboxFeatures
    ConfigSchema map[string]any  // JSON Schema for profile config

    // Methods
    OnInitialize func(ctx *Context, config map[string]any) error
    OnShutdown   func(ctx *Context) error

    // Sandbox lifecycle
    CreateSandbox    func(ctx *Context, req *SandboxCreateRequest) (*SandboxCreateResponse, error)
    DestroySandbox   func(ctx *Context, req *SandboxDestroyRequest) (*SandboxDestroyResponse, error)

    // Execution
    Exec             func(ctx *Context, req *SandboxExecRequest) (*SandboxExecResponse, error)

    // File operations (optional — only if provider supports filesystem isolation)
    WriteFile        func(ctx *Context, req *SandboxWriteFileRequest) error
    ReadFile         func(ctx *Context, req *SandboxReadFileRequest) (*SandboxReadFileResponse, error)
    Stat             func(ctx *Context, req *SandboxStatRequest) (*SandboxStatResponse, error)

    // Streaming (optional)
    ExecStream       func(ctx *Context, req *SandboxExecRequest, onData func(chunk []byte)) (*SandboxExecResponse, error)
}

// RegisterSandboxProvider is called in the extension's main() to register
// with the SDK handler. This is the entry point for all sandbox providers.
func RegisterSandboxProvider(p *SandboxProvider) {
    // Called by the SDK Serve() method to register the type
    servedTypes["sandbox_provider"] = p
}

// SandboxFeatures describes what the provider supports
type SandboxFeatures struct {
    Isolation              string   // "none" | "process" | "os-level" | "hardware"
    OS                     []string // supported host OSes
    Arch                   []string // supported host architectures
    NetworkModes           []string
    Rootless               bool
    FilesystemIsolation    bool
    ImageRequired          bool
    MaxCommandLength       int
    MaxOutputBytes         int
    SupportsSignals        bool
    SupportsTimeout        bool
    SupportsEnvIsolation   bool
    SupportsOverlayfs      bool
    SupportsMounts         bool
    SupportsPullImage      bool
    MaxConcurrentSandboxes int
}
```

### 3.5 Protocol Wire Messages

New JSONL methods for sandbox operations:

```
┌────────────────────────────────────────────────┐
│ Method             │ Direction  │ Description   │
├────────────────────┼────────────┼───────────────┤
│ sandbox/exec       │ req→res    │ Execute cmd   │
│ sandbox/create     │ req→res    │ Create sbx    │
│ sandbox/destroy    │ req→res    │ Destroy sbx   │
│ sandbox/write-file │ req→res    │ Write file    │
│ sandbox/read-file  │ req→res    │ Read file     │
│ sandbox/stat       │ req→res    │ Stat file     │
│ sandbox/exec-stream│ req→stream │ Streaming exec│
│ sandbox/log        │ ←event     │ Provider log  │
│ sandbox/event      │ ←event     │ Lifecycle     │
└────────────────────────────────────────────────┘
```

**Exec request/response example:**

```json
// Agent → Sandbox Provider
{
  "id": "sb-exec-42",
  "method": "sandbox/exec",
  "params": {
    "command": "npm test",
    "args": [],
    "working_dir": "/home/user/project",
    "env": {"NODE_ENV": "test", "HOME": "/home/user"},
    "timeout_seconds": 120,
    "sandbox_id": "",
    "stream": false
  }
}

// Sandbox Provider → Agent
{
  "id": "sb-exec-42",
  "result": {
    "stdout": "PASS tests/index.test.js (42ms)\n...",
    "stderr": "",
    "exit_code": 0,
    "truncated": false,
    "duration_ms": 42300
  }
}
```

### 3.6 Registration Flow

```
Agent                        Sandbox Provider Extension
  │                                      │
  │── initialize ───────────────────────▶│
  │    {protocolVersion: "2026-06-03"}   │
  │                                      │
  │◀── capabilities ────────────────────│
  │    {capabilities: {                  │
  │      sandbox_provider: {             │
  │        name: "local",                │
  │        methods: ["sandbox/exec",...],│
  │        features: {...},              │
  │        config_schema: {...}          │
  │      }                               │
  │    }}                                 │
  │                                      │
  │── sandbox/create ───────────────────▶│
  │    {config: {shellPath: "/bin/bash"}}│
  │◀── sandbox/create response ─────────│
  │    {sandbox_id: "sbx-1", ready: true}│
  │                                      │
  │── sandbox/exec ─────────────────────▶│
  │    {command: "ls -la"}               │
  │◀── sandbox/exec response ───────────│
  │    {stdout: "...", exit_code: 0}     │
  │                                      │
  │── shutdown ─────────────────────────▶│
```

---

## 4. Agent Dispatch for Sandboxed Tool Calls

### 4.1 Architecture

The agent loop needs a `SandboxRouter` that sits between tool execution and the actual operations:

```
Agent Loop
    │
    ▼
Tool Call (e.g., bash "npm install")
    │
    ├─▶ Profile: is this tool sandboxed?
    │      │
    │      No ──▶ Direct operations (local filesystem/process)
    │      │
    │      Yes ──▶ SandboxRouter
    │                  │
    │                  ├─▶ Resolve active provider from profile
    │                  │     • Profile says "local" → use extension "local"
    │                  │     • Profile says "auto" → match best from registered
    │                  │
    │                  ├─▶ Get/create sandbox instance
    │                  │     • Ephemeral (default): create per exec
    │                  │     • Persistent: reuse sandbox_id across calls
    │                  │
    │                  ├─▶ Translate tool call into sandbox provider method
    │                  │     • bash.Exec → sandbox/exec
    │                  │     • bash.Exec + file read → sandbox/exec + sandbox/read-file
    │                  │
    │                  └─▶ Return result → format into ToolResult
    │
    ▼
Tool Result returned to agent loop
```

### 4.2 SandboxRouter Core

```go
// xor-agent/sandbox/router.go

// SandboxRouter manages the active sandbox provider and routes tool calls.
// It is a core agent component but contains NO sandbox implementation logic.
type SandboxRouter struct {
    mu          sync.RWMutex
    providers   map[string]*SandboxProviderClient  // registered providers
    active      string                              // name of active provider
    config      map[string]any                      // active provider's config
    sandboxes   map[string]string                    // sandbox_id → provider name
    toolAdapter *ToolSandboxAdapter
}

type SandboxProviderClient struct {
    Name      string
    Client    *jsonl.Client         // subprocess JSONL connection
    Features  SandboxFeatures
    Methods   map[string]bool       // which methods are available
}

// ResolveProvider determines which sandbox provider to use for this call.
// Priority: 1. Tool-level override  2. Profile sandbox.provider  3. "local" default
func (r *SandboxRouter) ResolveProvider(toolName string, params map[string]any) (*SandboxProviderClient, error) {
    r.mu.RLock()
    defer r.mu.RUnlock()

    // Tool-level override
    if toolProvider, ok := params["_sandbox_provider"].(string); ok {
        if p, found := r.providers[toolProvider]; found {
            return p, nil
        }
        return nil, fmt.Errorf("sandbox provider %q not loaded", toolProvider)
    }

    // Active profile provider
    if p, found := r.providers[r.active]; found {
        return p, nil
    }

    // Fallback to "local"
    if p, found := r.providers["local"]; found {
        return p, nil
    }

    return nil, fmt.Errorf("no sandbox provider available")
}

// ExecSandboxed routes a tool execution through the sandbox provider.
func (r *SandboxRouter) ExecSandboxed(ctx context.Context, call ToolCall) (*ToolResult, error) {
    provider, err := r.ResolveProvider(call.Name, call.Args)
    if err != nil {
        return errorResult(err), nil
    }

    // Build the sandbox/exec request from the tool call
    command, err := r.toolAdapter.BuildCommand(call)
    if err != nil {
        return errorResult(err), nil
    }

    req := &SandboxExecRequest{
        Command:    command,
        WorkingDir: resolveCWD(call.Args),
        Env:        buildEnv(call.Args),
        Timeout:    resolveTimeout(call.Args, 30),
    }

    resp, err := provider.Client.Call(ctx, "sandbox/exec", req)
    if err != nil {
        return errorResult(fmt.Errorf("sandbox exec failed: %w", err)), nil
    }

    return r.toolAdapter.FormatResult(call, resp)
}

// RegisterProvider is called by the ExtensionManager when a SandboxProvider
// extension connects and announces its capabilities.
func (r *SandboxRouter) RegisterProvider(client *SandboxProviderClient) error {
    r.mu.Lock()
    defer r.mu.Unlock()
    r.providers[client.Name] = client
    return nil
}
```

### 4.3 ToolSandboxAdapter

Each sandboxed tool needs an adapter that translates between the tool's natural interface and the sandbox provider's generic `sandbox/exec` interface:

```go
// xor-agent/sandbox/adapter.go

// ToolSandboxAdapter converts tool calls into sandbox exec requests
// and sandbox responses into tool results.
type ToolSandboxAdapter struct {
    truncator *TruncationEngine     // shared truncation (reuse from tool system)
}

// BuildCommand translates a tool call into a shell command for the sandbox.
func (a *ToolSandboxAdapter) BuildCommand(call ToolCall) (string, error) {
    switch call.Name {
    case "bash":
        return call.Args["command"].(string), nil

    case "grep":
        pattern, _ := call.Args["pattern"].(string)
        path, _ := call.Args["path"].(string)
        return fmt.Sprintf("grep -rn '%s' '%s' 2>/dev/null | head -2000", escape(pattern), escape(path)), nil

    case "find":
        pattern, _ := call.Args["pattern"].(string)
        path, _ := call.Args["path"].(string)
        return fmt.Sprintf("find '%s' -name '%s' 2>/dev/null | head -1000", escape(path), escape(pattern)), nil

    case "ls":
        path, _ := call.Args["path"].(string)
        return fmt.Sprintf("ls -la '%s' 2>/dev/null", escape(path)), nil

    case "read":
        path, _ := call.Args["path"].(string)
        // For sandboxed reads, we use sandbox/read-file if available
        // otherwise fall back to sandbox/exec with cat
        return fmt.Sprintf("cat '%s' 2>/dev/null", escape(path)), nil

    default:
        return "", fmt.Errorf("no sandbox adapter for tool %q", call.Name)
    }
}

// FormatResult converts a sandbox exec response into a ToolResult.
func (a *ToolSandboxAdapter) FormatResult(call ToolCall, resp *SandboxExecResponse) (*ToolResult, error) {
    // Apply truncation
    trunc := a.truncator.TruncateTail(resp.Stdout, TruncationOptions{
        MaxLines: 2000,
        MaxBytes: 50 * 1024,
    })

    return &ToolResult{
        Content: []ContentBlock{
            {Type: ContentText, Text: trunc.Content},
        },
        Details: map[string]any{
            "exit_code":  resp.ExitCode,
            "truncated":  trunc.Truncated,
            "duration_ms": resp.DurationMs,
        },
        IsError: resp.ExitCode != 0,
    }, nil
}
```

### 4.4 Dispatch Sequence Diagram

```
┌──────┐   ┌──────────┐   ┌────────────┐   ┌────────────────┐   ┌──────────────┐
│Agent │   │ToolSystem│   │SandboxRouter│   │Sandbox Provider│   │ Ops Interface│
│ Loop │   │          │   │            │   │ (subprocess)   │   │(Tool itself) │
└──┬───┘   └────┬─────┘   └─────┬──────┘   └───────┬────────┘   └──────┬───────┘
   │            │               │                   │                   │
   │ tool call  │               │                   │                   │
   │ bash "ls"  │               │                   │                   │
   │───────────▶│               │                   │                   │
   │            │               │                   │                   │
   │            │ is sandboxed? │                   │                   │
   │            │──── profile ──▶                   │                   │
   │            │  sandbox:     │                   │                   │
   │            │  provider:    │                   │                   │
   │            │  "local"      │                   │                   │
   │            │◀─────────────│                   │                   │
   │            │               │                   │                   │
   │            │ sandbox route│                   │                   │
   │            │──────────────▶                   │                   │
   │            │               │                   │                   │
   │            │               │ sandbox/exec      │                   │
   │            │               │ {"command":"ls"}  │                   │
   │            │               │──────────────────▶│                   │
   │            │               │                   │                   │
   │            │               │       ┌───────────────────────────┐   │
   │            │               │       │ Provider resolves cmd:   │   │
   │            │               │       │ os/exec.Command("ls")    │   │
   │            │               │       │ or: runsc exec ... ls    │   │
   │            │               │       │ or: docker exec ... ls   │   │
   │            │               │       └───────────────────────────┘   │
   │            │               │                   │                   │
   │            │               │◀──────────────────│                   │
   │            │               │ {stdout,exit_code}│                   │
   │            │               │                   │                   │
   │            │◀──────────────│                   │                   │
   │            │ ToolResult    │                   │                   │
   │◀───────────│               │                   │                   │
   │            │               │                   │                   │
```

### 4.5 Tool-Level Sandbox Override

Individual tool calls can override the sandbox provider via a special argument:

```json
// Agent sends a bash command that should run in a Docker container
{
  "name": "bash",
  "arguments": {
    "command": "npm run build",
    "_sandbox_provider": "docker",     // ← hidden from LLM schema, internal only
    "_sandbox_config": {
      "image": "node:20-alpine",
      "network": "host"
    }
  }
}
```

These underscore-prefixed arguments are stripped before the tool schema is sent to the LLM. They are injected by:
1. **Profile rules:** "always run npm commands in docker"
2. **Pre-execution hooks:** a hook that inspects the command and overrides
3. **Manual profile overrides:** user sets per-tool sandbox provider in profile

---

## 5. New Profile YAML Schema for Sandbox

### 5.1 Before (current design)

```yaml
sandbox:
  mode: gvisor                       # top-level mode
  defaultImage: "alpine:latest"
  network: none
  writable: false
  policy: deny-all
  timeout: 30s

tools:
  sandboxed: [bash]
```

### 5.2 After (plugin-based)

```yaml
# ~/.xor/profiles/secure-coding.yaml
name: secure-coding
description: "Hardened profile using gVisor sandbox"

sandbox:
  provider: gvisor                   # references a SandboxProvider extension
  config:                            # provider-specific config (schema from extension)
    image: "alpine:latest"
    network: none
    writable: false
    timeout: 30
    memory_limit_mb: 512
    cpu_limit: 1.0

tools:
  sandboxed:                          # tools that route through the sandbox provider
    - name: bash
      provider: gvisor               # per-tool override (optional)
    - name: npm                       # sandbox npm specifically
      command: bash
      provider: docker
      config:
        image: "node:20-alpine"
```

### 5.3 Full Schema Definition

```yaml
# sandbox block in profile
sandbox:
  # Required: name of the registered SandboxProvider extension to use
  # Can be "local", "gvisor", "docker", or any custom provider.
  # Special value "auto" = agent picks best available for the platform.
  provider: <string>

  # Optional: provider-specific configuration
  # The JSON Schema for this is defined by the extension's capabilities.
  config:
    # Common fields (supported by most providers):
    timeout: <integer>           # default timeout in seconds
    env: <map<string,string>>    # extra environment variables

    # Container-specific (gvisor, docker):
    image: <string>              # OCI image reference
    network: <none|host|sandbox> # network mode
    writable: <boolean>          # allow filesystem writes
    mounts:
      - source: <string>         # host path
        destination: <string>    # sandbox path
        read_only: <boolean>

    # Resource limits (provider-dependent):
    memory_limit_mb: <integer>
    cpu_limit: <float>

  # Provider selection hints (when provider = "auto")
  requirements:
    isolation: <process|os-level|hardware>   # minimum isolation level
    network_allowed: <boolean>
    filesystem_isolation: <boolean>
    linux_only: <boolean>                    # if true, fallback on darwin
```

### 5.4 Profiles Without Sandboxing

```yaml
name: quick-script
description: "Minimal profile — no sandbox overhead"

# sandbox block completely absent → agent doesn't load any sandbox provider
# tools run directly on the host with no isolation

tools:
  sandboxed: []  # no tools need sandboxing
```

### 5.5 The `auto` Provider

When `sandbox.provider: auto`, the agent selects the best available provider at startup:

```go
func (r *SandboxRouter) SelectBestProvider(requirements SandboxRequirements) string {
    candidates := r.listCompatibleProviders(requirements)

    // Preference order (hardcoded, could be configurable):
    // 1. Most isolated that works on this platform
    // 2. "gvisor" if on Linux + runsc available
    // 3. "docker" if Docker socket available
    // 4. "local" as universal fallback

    if _, ok := candidates["gvisor"]; ok && runtime.GOOS == "linux" {
        return "gvisor"
    }
    if _, ok := candidates["docker"]; ok {
        return "docker"
    }
    return "local"  // always available
}
```

---

## 6. The "local" Default Sandbox Provider

### 6.1 Purpose

The `local` provider runs commands directly on the host machine using `os/exec`. It provides **process-level isolation** (separate process, separate PID namespace at the OS level, but no container boundaries). It is the universal fallback and the default when no other sandbox provider is installed.

### 6.2 Capabilities

```json
{
  "name": "local",
  "version": "1.0.0",
  "features": {
    "isolation": "process",
    "os": ["linux", "darwin", "windows"],
    "arch": ["amd64", "arm64"],
    "network_modes": ["host"],
    "rootless": true,
    "filesystem_isolation": false,
    "image_required": false,
    "max_command_length": 131072,
    "max_output_bytes": 10485760,
    "supports_signals": true,
    "supports_timeout": true,
    "supports_env_isolation": true,
    "supports_overlayfs": false,
    "supports_mounts": false,
    "max_concurrent_sandboxes": 0
  }
}
```

### 6.3 Implementation (Go)

```go
// extensions/sandbox-local/main.go

package main

import (
    "context"
    "os"
    "os/exec"
    "time"

    "xor/extension/api"
)

func main() {
    api.RegisterSandboxProvider(&api.SandboxProvider{
        Name:        "local",
        Version:     "1.0.0",
        Description: "Direct process execution (no container isolation)",
        Features: api.SandboxFeatures{
            Isolation:            "process",
            OS:                   []string{"linux", "darwin", "windows"},
            Arch:                 []string{"amd64", "arm64"},
            NetworkModes:         []string{"host"},
            Rootless:             true,
            SupportsTimeout:      true,
            SupportsSignals:      true,
            SupportsEnvIsolation: true,
        },
        ConfigSchema: map[string]any{
            "type": "object",
            "properties": map[string]any{
                "shellPath": map[string]any{
                    "type":    "string",
                    "default": "/bin/sh",
                },
                "commandPrefix": map[string]any{
                    "type":    "string",
                    "default": "set -e",
                },
            },
        },
        OnInitialize: func(ctx *api.Context, config map[string]any) error {
            shellPath, _ := config["shellPath"].(string)
            if shellPath == "" {
                shellPath = "/bin/sh"
            }
            ctx.Set("shellPath", shellPath)
            return nil
        },
        Exec: func(ctx *api.Context, req *api.SandboxExecRequest) (*api.SandboxExecResponse, error) {
            shellPath, _ := ctx.Get("shellPath").(string)
            if shellPath == "" {
                shellPath = "/bin/sh"
            }

            cmdCtx, cancel := context.WithTimeout(context.Background(),
                time.Duration(req.TimeoutSeconds)*time.Second)
            defer cancel()

            cmd := exec.CommandContext(cmdCtx, shellPath, "-c", req.Command)
            cmd.Dir = req.WorkingDir
            cmd.Env = mergeEnv(os.Environ(), req.Env)

            start := time.Now()
            output, err := cmd.CombinedOutput()
            duration := time.Since(start)

            exitCode := 0
            if err != nil {
                if exitErr, ok := err.(*exec.ExitError); ok {
                    exitCode = exitErr.ExitCode()
                } else if cmdCtx.Err() == context.DeadlineExceeded {
                    exitCode = 124  // timeout exit code
                } else {
                    return nil, err
                }
            }

            stdout := string(output)
            truncated := false
            maxBytes := req.MaxOutputBytes
            if maxBytes == 0 {
                maxBytes = 10 * 1024 * 1024  // 10MB default
            }
            if len(stdout) > maxBytes {
                stdout = stdout[:maxBytes] + "\n... [output truncated]"
                truncated = true
            }

            return &api.SandboxExecResponse{
                Stdout:    stdout,
                ExitCode:  exitCode,
                Truncated: truncated,
                DurationMs: uint64(duration.Milliseconds()),
            }, nil
        },
    })

    api.Serve()
}

func mergeEnv(base, extra map[string]string) []string {
    env := os.Environ()
    for k, v := range extra {
        env = append(env, k+"="+v)
    }
    return env
}
```

### 6.4 Why "local" Is an Extension, Not Core

Despite being simple, making `local` a proper extension gives us:

- **Uniform code paths.** Every tool execution goes through the same `SandboxRouter` → `provider.Exec()` path, whether the provider is local, Docker, or gVisor. No special-casing.
- **Profile-driven selection.** You can write a profile that uses `docker` by default but falls back to `local` on machines without Docker. This works naturally because both are the same type.
- **Drop-in replacement.** A user can write their own "ultra-secure" provider and it works identically — no core changes. The `local` provider just happens to ship with xor.
- **No cost when unused.** If a profile doesn't reference `local`, the binary doesn't need to include it (though in practice it ships as a default).

### 6.5 Default Provider Registration

The `local` provider is registered as part of the default startup sequence:

```go
// xor-agent/agent.go — startup

func NewAgent(ctx context.Context, profile *Profile) (*Agent, error) {
    // ... other setup ...

    // Load sandbox provider extensions from profile
    for _, ref := range profile.Sandbox.Extensions {
        ext, err := extManager.LoadExtension(ctx, ref)
        if err != nil {
            return nil, fmt.Errorf("loading sandbox provider %q: %w", ref, err)
        }
        if ext.Type != TypeSandboxProvider {
            return nil, fmt.Errorf("extension %q is not a sandbox provider", ref)
        }
        sandboxRouter.RegisterProvider(ext.SandboxProvider())
    }

    // If no sandbox provider loaded AND profile references one, inject built-in "local"
    if profile.Sandbox.Provider != "" && !sandboxRouter.HasProvider(profile.Sandbox.Provider) {
        localExt := startBuiltinLocalProvider()  // starts "local" as embedded subprocess
        sandboxRouter.RegisterProvider(localExt)
    }

    // ... continue setup ...
}

// startBuiltinLocalProvider starts the embedded "local" sandbox provider
// as a subprocess of the built-in extension binary.
func startBuiltinLocalProvider() *SandboxProviderClient {
    // In development: locate the built binary at
    // $XOR_DEV/extensions/sandbox-local/sandbox-local
    //
    // In ship mode: extract from embedded FS and execute
    exe := locateExtensionBinary("sandbox-local")
    cmd := exec.Command(exe)

    client := jsonl.NewClient(cmd)
    capabilities := client.Initialize(ctx)
    return &SandboxProviderClient{
        Name:     "local",
        Client:   client,
        Features: capabilities.Features,
    }
}
```

---

## 7. Docker and gVisor Sandbox Providers

### 7.1 Docker Provider

#### Capabilities

```json
{
  "name": "docker",
  "version": "1.0.0",
  "features": {
    "isolation": "os-level",
    "os": ["linux", "darwin"],
    "arch": ["amd64", "arm64"],
    "network_modes": ["none", "host", "bridge"],
    "rootless": true,
    "filesystem_isolation": true,
    "image_required": true,
    "supports_mounts": true,
    "supports_signals": true,
    "supports_timeout": true,
    "supports_env_isolation": true,
    "supports_pull_image": true,
    "max_concurrent_sandboxes": 0
  }
}
```

#### Implementation Sketch

```go
// extensions/sandbox-docker/main.go
// Uses Docker SDK (docker/docker/client) to communicate with Docker daemon.

func (p *DockerProvider) Exec(ctx *api.Context, req *api.SandboxExecRequest) (*api.SandboxExecResponse, error) {
    // 1. If sandbox_id is empty, create ephemeral container
    containerID := req.SandboxId
    if containerID == "" {
        id, err := p.createContainer(ctx, req)
        if err != nil {
            return nil, err
        }
        containerID = id
        defer p.removeContainer(containerID)  // ephemeral
    }

    // 2. Create exec instance inside container
    execID, err := p.client.ContainerExecCreate(ctx, containerID, types.ExecConfig{
        Cmd:          []string{"/bin/sh", "-c", req.Command},
        WorkingDir:   req.WorkingDir,
        Env:          envToList(req.Env),
        AttachStdout: true,
        AttachStderr: true,
    })

    // 3. Attach and capture output
    resp, err := p.client.ContainerExecAttach(ctx, execID, types.ExecStartCheck{})
    defer resp.Close()

    // 4. Read output with truncation
    output, _ := io.ReadAll(resp.Reader)

    // 5. Get exit code
    inspect, _ := p.client.ContainerExecInspect(ctx, execID)

    return &SandboxExecResponse{
        Stdout:    string(output),
        ExitCode:  inspect.ExitCode,
        DurationMs: ...,
    }, nil
}
```

#### Profile Config

```yaml
sandbox:
  provider: docker
  config:
    image: "ubuntu:22.04"
    network: none
    memory_limit_mb: 512
    cpu_limit: 1.0
    mounts:
      - source: "{{.ProjectDir}}"
        destination: "/workspace"
        read_only: false
    env:
      CI: "true"
      HOME: "/workspace"
    # Docker-specific options
    pull_policy: "always"        # "always" | "missing" | "never"
    privileged: false
    remove_after: true
```

### 7.2 gVisor Provider

#### Capabilities

```json
{
  "name": "gvisor",
  "version": "1.0.0",
  "features": {
    "isolation": "os-level",
    "os": ["linux"],
    "arch": ["amd64", "arm64"],
    "network_modes": ["none", "host", "sandbox"],
    "rootless": true,
    "filesystem_isolation": true,
    "image_required": true,
    "supports_mounts": true,
    "supports_overlayfs": true,
    "supports_signals": true,
    "supports_timeout": true,
    "supports_pull_image": true,
    "max_concurrent_sandboxes": 8
  }
}
```

#### Implementation Sketch

```go
// extensions/sandbox-gvisor/main.go
// Bundles runsc binary + OCI rootfs.
// Uses go-containerregistry for image management.

func (p *GVisorProvider) Exec(ctx *api.Context, req *api.SandboxExecRequest) (*api.SandboxExecResponse, error) {
    // 1. Extract runsc binary if not cached
    runscPath := p.ensureRunscBinary()  // from embedded or cached

    // 2. Ensure OCI rootfs exists
    rootfsPath, err := p.ensureRootFS(ctx, req.Image)
    if err != nil {
        return nil, err
    }

    // 3. Build OCI bundle in temp directory
    bundleDir, err := os.MkdirTemp("", "gvisor-bundle-*")
    defer os.RemoveAll(bundleDir)

    config := p.buildOCIConfig(rootfsPath, req.Command, req.Env, req.Network)
    os.WriteFile(filepath.Join(bundleDir, "config.json"), config, 0644)

    // 4. Run with runsc
    containerID := fmt.Sprintf("xor-%x", rand.Uint64())
    cmd := exec.Command(runscPath, "--rootless", "run",
        "-bundle", bundleDir, containerID)

    output, err := cmd.CombinedOutput()
    // ... parse result ...
}
```

#### Profile Config

```yaml
sandbox:
  provider: gvisor
  config:
    image: "alpine:latest"
    network: none
    writable: false
    timeout: 60
    # gVisor-specific options
    memory_limit_mb: 256
    cpu_limit: 0.5
    overlay: true                # ephemeral overlay for writable sandbox
    strace_log: false            # enable syscall tracing for debugging
    file_access: "proxy"         # "proxy" (gofer) | "direct" (less secure)
```

### 7.3 Provider Comparison

| Feature | local | docker | gvisor |
|---------|-------|--------|--------|
| **Isolation level** | Process | OS-level (containers) | OS-level (gVisor kernel) |
| **Linux** | ✅ | ✅ | ✅ |
| **macOS** | ✅ | ✅ (Docker Desktop) | ❌ |
| **Windows** | ✅ | ✅ (WSL2) | ❌ |
| **Rootless** | ✅ | ✅ | ✅ |
| **Filesystem isolation** | ❌ | ✅ | ✅ |
| **Image management** | ❌ | `docker pull` | `go-containerregistry` |
| **Network sandbox** | ❌ (host only) | ✅ (bridge, none) | ✅ (netstack) |
| **Resource limits** | ❌ | ✅ (cgroups) | ✅ (runsc) |
| **Binary size overhead** | ~2MB | ~8MB (SDK) | ~35MB (runsc+rootfs) |
| **Requires daemon** | ❌ | ✅ (dockerd) | ❌ |

---

## 8. Migration Path from Embedded Sandbox

### Phase 1: Extraction (Current → MVP)
**Goal:** Move the existing embedded gVisor logic into a standalone extension binary without changing behavior.

```
Before:                        After:
┌─────────────────┐           ┌─────────────────┐    ┌────────────────────┐
│ xor-agent        │           │ xor-agent        │    │ extension gvisor   │
│ ┌─────────────┐ │           │ ┌─────────────┐ │    │ ┌─────────────────┐│
│ │SandboxManager│ │           │ │SandboxRouter │─┼────┤ │SandboxManager   ││
│ │ * runsc exec  │ │           │ │(dispatch only)│ │    │ │ * runsc exec    ││
│ │ * OCI bundle  │ │    ──▶   │ └─────────────┘ │    │ │ * OCI bundle    ││
│ │ * image mgmt  │ │           │                 │    │ │ * image mgmt   ││
│ └─────────────┘ │           └─────────────────┘    │ └─────────────────┘│
└─────────────────┘                                  └────────────────────┘
```

**Steps:**
1. Extract `SandboxManager` code from `xor-agent` into `extensions/sandbox-gvisor/`
2. Wrap it with the JSONL protocol handler from the Extension SDK
3. Create the `SandboxRouter` in `xor-agent` as a thin dispatch layer
4. Update the ExtensionManager to recognize `sandbox_provider` type
5. Add a migration flag `--legacy-sandbox` that preserves the old code path
6. Run full test suite with both old and new paths — verify identical results

### Phase 2: Local Provider (MVP)
**Goal:** Create the `local` provider for non-Linux platforms and profiles that don't need containers.

1. Write `extensions/sandbox-local/` (~100 lines Go)
2. Register it as a bundled default extension
3. Update default profile to use `sandbox.provider: local`
4. Remove the embedded runsc from the default build target
5. Remove the legacy `--legacy-sandbox` flag

### Phase 3: Profile Schema Migration
**Goal:** Update all profiles to the new schema.

1. Write a `xor migrate-profile` command that auto-converts old profile format:
   - `sandbox.mode: gvisor` → `sandbox.provider: gvisor` with equivalent config
   - `sandbox.mode: none` → remove `sandbox` block entirely
   - `sandbox.defaultImage` → `sandbox.config.image`
   - `sandbox.network` → `sandbox.config.network`
2. Print deprecation warning when old schema is detected
3. Support old schema for one minor version (v0.x → v1.0)

```yaml
# OLD (auto-detected, prints deprecation warning)
sandbox:
  mode: gvisor
  defaultImage: "alpine:latest"
  network: none

# Auto-converted to:
sandbox:
  provider: gvisor
  config:
    image: "alpine:latest"
    network: none
```

### Phase 4: Ship System Update
**Goal:** Ship system bundles per-extension binaries instead of `//go:embed runsc`.

1. `xor ship --profile secure-coding` inspects `sandbox.provider: gvisor`
2. Ship compiles `extensions/sandbox-gvisor/` and embeds its binary via `//go:embed`
3. The shipped binary no longer embeds `runsc` directly — it embeds the `sandbox-gvisor` extension which itself extracts and runs `runsc`
4. For profiles using `sandbox.provider: local`, only `sandbox-local` is embedded (~2MB)

### Phase 5: Deprecation
**Goal:** Remove old embedded code.

1. Delete `SandboxManager` struct and all OCI/runsc code from `xor-agent`
2. Delete `//go:embed runsc-*` and `//go:embed rootfs*` from ship generator
3. Remove `--legacy-sandbox` flag
4. All sandbox functionality lives exclusively in extensions

### Migration Compatibility Matrix

| Profile sandbox config | v0.x (before) | v0.x+1 (transition) | v1.0 (after) |
|---|---|---|---|
| `sandbox.mode: gvisor` | Uses embedded runsc | ✅ Uses gvisor extension + deprecation warning | ❌ Error: migrate profile |
| `sandbox.mode: none` | No sandbox | ✅ No sandbox | ✅ No sandbox |
| `sandbox.provider: gvisor` | ❌ Unknown field | ✅ Uses gvisor extension | ✅ Uses gvisor extension |
| `sandbox.provider: local` | ❌ Unknown field | ✅ Uses local extension | ✅ Uses local extension |

---

## 9. Ship System: Bundling Sandbox Provider Extensions

### 9.1 Current Ship Pipeline

```
Current (embedded runsc):
  xor ship --profile secure-coding
    → Compile extensions
    → //go:embed runsc-linux-amd64  (always, even if not needed)
    → //go:embed rootfs.tar.gz      (always)
    → Compile final binary
```

### 9.2 New Ship Pipeline

```
New (plugin-based):
  xor ship --profile secure-coding
    → Read profile.sandbox.provider = "gvisor"
    → Compile sandbox-gvisor extension
      → go build -o tmp/extensions/sandbox-gvisor ./extensions/sandbox-gvisor/
    → Compile tool/hook extensions (code-review, vuln-scan)
    → Generate embed source:
      //go:embed tmp/extensions/sandbox-gvisor
      var gvisorBinary []byte
      //go:embed tmp/extensions/code-review
      var codeReviewBinary []byte
    → Compile final binary
      (NO runsc embedded — it's inside the sandbox-gvisor extension)
      (NO rootfs embedded — it's cached or bundled inside the extension)
```

### 9.3 Bundling Strategy by Provider

| Profile Sandbox Provider | What Gets Embedded | Binary Size Impact |
|---|---|---|
| `local` (or none) | `sandbox-local` binary | +2 MB |
| `gvisor` | `sandbox-gvisor` binary + embedded `runsc` + rootfs | +37 MB |
| `docker` | `sandbox-docker` binary | +8 MB |
| `auto` | `sandbox-local` (fallback) + `sandbox-gvisor` if Linux target | +2–39 MB |

### 9.4 Code Generation for Ship

```go
// xor-cli/ship/generator.go

func (s *ShipGenerator) resolveSandboxProvider(profile *Profile, target Target) ([]EmbedAsset, error) {
    provider := profile.Sandbox.Provider
    if provider == "" || provider == "none" {
        return nil, nil  // no sandbox, no embed
    }

    var assets []EmbedAsset

    switch provider {
    case "auto":
        // Embed local always, gvisor only for linux targets
        assets = append(assets, s.compileExtension("sandbox-local", target))
        if target.OS == "linux" {
            assets = append(assets, s.compileExtension("sandbox-gvisor", target))
        }

    case "local":
        assets = append(assets, s.compileExtension("sandbox-local", target))

    case "gvisor":
        gvisorExt := s.compileExtension("sandbox-gvisor", target)
        assets = append(assets, gvisorExt)
        // Note: the sandbox-gvisor extension itself embeds runsc + rootfs
        // via its own //go:embed directives — no need to embed them here

    case "docker":
        assets = append(assets, s.compileExtension("sandbox-docker", target))

    default:
        // Custom provider extension
        assets = append(assets, s.compileExtension(provider, target))
    }

    return assets, nil
}
```

### 9.5 Extension Extraction at Runtime

In the shipped binary, sandbox provider extensions are extracted and started:

```go
// xor-agent/agent.go — startup

// extractExtension extracts an embedded extension binary to a cache directory
// and makes it executable. Returns the path.
func extractExtension(data []byte, name string) (string, error) {
    cacheDir := filepath.Join(xorCacheDir, "extensions")
    os.MkdirAll(cacheDir, 0755)

    extPath := filepath.Join(cacheDir, name)
    if err := os.WriteFile(extPath, data, 0755); err != nil {
        return "", err
    }
    return extPath, nil
}

func (a *Agent) startSandboxProvider(profile *Profile) error {
    providerName := profile.Sandbox.Provider
    if providerName == "" || providerName == "none" {
        return nil
    }

    // 1. Check if provider is already registered (dev mode — run from source)
    if a.sandboxRouter.HasProvider(providerName) {
        return nil
    }

    // 2. Look for embedded binary
    extData, ok := embeddedExtensions[providerName]
    if !ok {
        // 3. Fallback: look in Xor's extension directory
        extPath := filepath.Join(xorExtensionsDir, providerName, providerName)
        if _, err := os.Stat(extPath); err == nil {
            return a.startExtensionBinary(providerName, extPath)
        }

        // 4. Last resort: start bundled "local" provider
        localData, ok := embeddedExtensions["sandbox-local"]
        if !ok {
            return fmt.Errorf("no sandbox provider available (neither %q nor 'local' found)", providerName)
        }
        return a.startExtensionBinary("local", localData)
    }

    return a.startExtensionBinary(providerName, extData)
}
```

### 9.6 Development Mode

During development, sandbox provider extensions are compiled from source:

```go
// xor-agent/dev.go (not included in ship binary)

func (a *Agent) devLoadSandboxExtension(name string) error {
    // Extensions are at ~/.xor/extensions/<name>/
    srcDir := filepath.Join(homeDir, ".xor", "extensions", name)

    // Check for existing compiled binary
    binPath := filepath.Join(srcDir, name)
    if _, err := os.Stat(binPath); err == nil {
        // Check if source is newer
        return a.startExtensionBinary(name, binPath)
    }

    // Compile from source
    cmd := exec.Command("go", "build", "-o", binPath, "./...")
    cmd.Dir = srcDir
    if output, err := cmd.CombinedOutput(); err != nil {
        return fmt.Errorf("compile sandbox extension %q: %w\n%s", name, err, output)
    }

    return a.startExtensionBinary(name, binPath)
}
```

### 9.7 Cross-Compilation Considerations

When shipping for a different target platform:

```bash
# Ship for linux/arm64 from a darwin/amd64 dev machine
xor ship --profile secure-coding --target linux/arm64

# This must cross-compile:
# 1. The main agent binary (GOOS=linux GOARCH=arm64 go build)
# 2. ALL extension binaries (GOOS=linux GOARCH=arm64 go build)
# 3. Sandbox provider extensions (GOOS=linux GOARCH=arm64 go build)
#
# runsc binary is already cross-platform (embedded as raw bytes)
# Rootfs is architecture-independent
```

The ship system passes `GOOS` and `GOARCH` to all extension builds:

```go
func (s *ShipGenerator) compileExtension(name string, target Target) EmbedAsset {
    buildDir := filepath.Join(s.tmpDir, "extensions")
    os.MkdirAll(buildDir, 0755)

    srcDir := filepath.Join(s.extensionsDir, name)
    outPath := filepath.Join(buildDir, name)

    cmd := exec.Command("go", "build", "-o", outPath, "-ldflags=-s -w", "./...")
    cmd.Dir = srcDir
    cmd.Env = append(os.Environ(),
        "GOOS="+target.OS,
        "GOARCH="+target.Arch,
        "CGO_ENABLED=0",
    )

    if output, err := cmd.CombinedOutput(); err != nil {
        log.Fatalf("cross-compile sandbox extension %q: %v\n%s", name, err, output)
    }

    data, _ := os.ReadFile(outPath)
    return EmbedAsset{Name: name, Data: data}
}
```

---

## 10. Edge Cases and Failure Modes

### 10.1 Provider Not Found

```
Scenario: Profile says sandbox.provider: gvisor, but the extension isn't installed.
Resolution:
  1. Agent logs error: "Sandbox provider 'gvisor' not found"
  2. Agent falls back to 'local' provider
  3. Agent prints warning to user: "gvisor sandbox unavailable, using local (no isolation)"
  4. If user set sandbox.requirements.isolation: os-level, agent refuses to start
```

### 10.2 Provider Crash

```
Scenario: Sandbox provider subprocess crashes mid-execution.
Resolution:
  1. SandboxRouter detects broken pipe / connection close
  2. All in-flight exec calls return error: "sandbox provider crashed"
  3. Agent logs the crash with stderr from the subprocess
  4. Agent automatically restarts the provider subprocess
  5. Next exec call reuses restarted provider
  6. If crash happens 3 times in 60 seconds, agent disables the provider
```

### 10.3 Platform Mismatch

```
Scenario: User selects gVisor on macOS.
Resolution:
  1. Agent calls sandbox-gvisor's initialize / capability check
  2. extension returns: features.os = ["linux"] — not compatible
  3. Agent logs: "gvisor not available on darwin/arm64"
  4. If profile says provider: auto, agent auto-selects next-best
  5. If profile says provider: gvisor (explicit), agent prints error + falls back to local
```

### 10.4 Timeout Propagation

```
Scenario: Tool calls bash with timeout=300s, but sandbox provider default is 30s.
Resolution:
  1. SandboxRouter passes the tool-level timeout to sandbox/exec
  2. Provider respects per-call timeout (field in SandboxExecRequest)
  3. Provider kills the process and returns exit code 124
  4. Agent formats result normally (exit_code: 124, stderr: "timeout")
```

### 10.5 Concurrent Sandbox Limits

```
Scenario: Agent tries to create 20 concurrent sandboxes but provider max is 8.
Resolution:
  1. Provider returns error: "max concurrent sandboxes reached (8)"
  2. SandboxRouter queues the request with backoff
  3. Agent shows "sandbox busy, queued..." in progress indicator
  4. When a sandbox is freed, queued request proceeds
  5. If queue timeout exceeds tool timeout, request fails gracefully
```

### 10.6 Write-Heavy Tools in Read-Only Sandbox

```
Scenario: Profile says writable: false, but tool tries to write a file.
Resolution:
  1. Sandbox provider returns error: "read-only sandbox"
  2. Agent logs: "tool 'write' attempted file write in read-only sandbox"
  3. Tool result: isError: true with message "sandbox is read-only — use profile with writable sandbox"
  4. Agent does NOT crash — continues with next tool call
```

### 10.7 Multiple Sandbox Providers in One Session

```
Scenario: Profile sandboxes bash in "gvisor" and npm in "docker".
Resolution:
  1. Profile defines per-tool provider:
     tools:
       sandboxed:
         - name: bash
           provider: gvisor
         - name: bash
           command: npm*
           provider: docker
  2. SandboxRouter maintains separate sandbox instances per provider
  3. Each tool call is routed to the correct provider
  4. File operations across providers: NOT supported (each has isolated filesystem)
```

---

## 11. Implementation Phases

### Phase 0: Foundation (Week 1)
- [ ] Add `SandboxProviderClient` struct to `xor-agent`
- [ ] Add `SandboxRouter` with `RegisterProvider()` and `SelectProvider()` methods
- [ ] Add `TypeSandboxProvider` to extension type enum
- [ ] Update JSONL protocol to handle `sandbox_provider` capability block in handshake
- [ ] Write `SandboxProvider` Go SDK types (in `xor/extension/api/`)

### Phase 1: Local Provider (Week 2)
- [ ] Create `extensions/sandbox-local/` with full SDK implementation
- [ ] Add built-in local provider startup in `NewAgent()`
- [ ] Update `default` profile to use `sandbox.provider: local`
- [ ] Write `ToolSandboxAdapter` for bash (MVP: only bash is sandboxed)
- [ ] Write tests: local sandbox exec, signal handling, timeout, env isolation

### Phase 2: Router Integration (Week 2-3)
- [ ] Integrate `SandboxRouter` into agent tool execution path
- [ ] Remove direct `SandboxManager` import from tool execution
- [ ] Update profile schema to support new `sandbox.provider` + `sandbox.config`
- [ ] Add old-schema detection + deprecation warning
- [ ] Write `xor migrate-profile` command
- [ ] Update tool system's `createCodingTools()` to accept sandbox router

### Phase 3: gVisor Extraction (Week 3-4)
- [ ] Create `extensions/sandbox-gvisor/` by extracting existing code
- [ ] Wrap extracted code with JSONL protocol handler
- [ ] Add runsc binary embedding in extension (not in main binary)
- [ ] Add OCI image caching in extension
- [ ] Test: gvisor extension produces identical results to old embedded path
- [ ] Remove `--legacy-sandbox` flag after validation

### Phase 4: Ship System Update (Week 4)
- [ ] Update ship generator to resolve and compile sandbox provider extensions
- [ ] Remove `//go:embed runsc*` and `//go:embed rootfs*` from ship generator
- [ ] Add per-architecture extension compilation
- [ ] Remove old `SandboxManager` code from `xor-agent`

### Phase 5: Advanced Providers (Week 5+)
- [ ] Create Docker provider as reference implementation
- [ ] Add per-tool provider override in profile
- [ ] Add `auto` provider selection logic
- [ ] Add streaming exec support (`sandbox/exec-stream`)

---

## References

- [[xor-extension-system]] — Extension subprocess protocol, JSONL message format
- [[xor-profiles]] — Profile structure and inheritance model
- [[xor-ship-system]] — Compilation and embedding pipeline for single-binary distribution
- [[xor-tool-system-architecture]] — Operations Plugin Pattern for tool I/O abstraction
- [[xor-sandbox-integration]] — **Superseded** by this proposal
- [Observations: Extension system Go subprocess vs plugin](./sources/obs-2026-06-02-extension-system-go-subprocess-over-go-plugin.md)
- [OCI Runtime Specification](https://github.com/opencontainers/runtime-spec)
- Docker Engine API — Container exec reference
