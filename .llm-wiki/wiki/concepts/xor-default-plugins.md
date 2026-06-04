---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# xor-agent: Default Plugins

**Layer:** [[xor-agent]] (Agent Framework)
**Parent:** [[xor-agent]]

## Concept

Default plugins are the bundled collection of extension modules that ship with xor to provide core functionality. They cover sandbox providers (command isolation), built-in tools (file operations, shell execution), and infrastructure hooks (session management, compaction). Users get a working agent out of the box without installing any additional extensions.

Default plugins are distinguished from user-installed plugins only by their source location and priority level — they use the same extension protocol (JSONL subprocess or in-process binding) and follow the same lifecycle as third-party extensions.

## Default Plugin Catalog

The following plugins ship with every xor binary:

| Name | Type | Priority | Status | Description | Tools Registered | Config | Dependencies |
|------|------|----------|--------|-------------|------------------|--------|-------------|
| `sandbox-local` | `sandbox` | Core | ✅ Active | Local command execution via `os/exec` | Provides sandbox backend for `bash` | `sandbox.config.timeout`, `sandbox.config.network` | None (stdlib) |
| `sandbox-docker` | `sandbox` | Optional | ⏳ Speculative | Docker-based command isolation | Provides sandbox backend for `bash` | `sandbox.config.image`, `sandbox.config.volumes` | Docker Engine |
| `tools-edit` | `tool` | Core | ✅ Active | Read/write/edit/grep/find/ls file operations | `read`, `write`, `edit`, `grep`, `find`, `ls` | None | None (stdlib) |
| `tools-bash` | `tool` | Core | ✅ Active | Shell command execution via sandbox provider | `bash` | Delegates to active `sandbox.provider` | Active sandbox provider |
| `session-store` | `hook` | Core | ✅ Active | JSONL session persistence and resume | N/A (use hooks) | `session.dir`, `session.autoSave` | None (stdlib) |
| `compaction` | `hook` | Core | ✅ Active | Context window compaction via summarization | N/A (use hooks) | `compaction.enabled`, `compaction.keepRecentTokens` | LLM provider |

### Plugin Details

#### sandbox-local (Core Sandbox Provider)

Provides command isolation via direct `os/exec` subprocess with no additional sandboxing. Always available, requires zero dependencies.

```yaml
# Referenced in profile:
sandbox:
  provider: local
  config:
    timeout: 30
    network: none
```

**Implementation:** In-process Go code. Not a subprocess extension (always runs in the agent process for performance).

See [[xor-plugin-sandbox-provider#local-default-provider]] for the full interface and implementation.

---

#### sandbox-docker (Speculative Sandbox Provider)

Provides Docker container-based command isolation. Requires Docker Engine on the host. Communicates via the Docker SDK.

```yaml
# Referenced in profile:
sandbox:
  provider: docker
  config:
    timeout: 60
    image: "ubuntu:22.04"
    memoryMb: 2048
```

**Implementation:** Subprocess extension compiled to a standalone Go binary, communicating via JSONL.

---

#### tools-edit (Core Tool Plugin)

Provides the standard file manipulation tool set. These are the tools the LLM uses to read, write, and modify project files.

```go
// Registered tools:
tools: [
    { name: "read",  description: "Read file contents" },
    { name: "write", description: "Write file" },
    { name: "edit",  description: "Edit via text replacement" },
    { name: "grep",  description: "Search file contents" },
    { name: "find",  description: "Find files by pattern" },
    { name: "ls",    description: "List directory" },
]
```

**Implementation:** In-process Go code. These tools are critical-path operations called frequently by the LLM, so subprocess overhead is unacceptable. They are compiled directly into the agent binary.

**Tool specification:** See [[xor-tool-system]] for the tool interface, parameter schemas, and execution semantics.

---

#### tools-bash (Core Shell Tool)

Provides the `bash` tool that delegates to the active sandbox provider. Unlike `tools-edit` which runs directly, `tools-bash` always routes through the sandbox layer.

```go
// xor-agent/tools/bash.go (simplified)

type BashTool struct {
    sandboxProvider *SandboxProvider  // resolved from profile
}

func (t *BashTool) Execute(ctx context.Context, params map[string]any) (*ToolResult, error) {
    command, _ := params["command"].(string)
    timeout, _ := params["timeout"].(float64)

    result, err := (*t.sandboxProvider).Execute(ctx, sandbox.Command{
        Command: command,
        Timeout: int(timeout),
    }, sandbox.ExecuteOptions{})

    if err != nil {
        return errorResult(err)
    }

    return &ToolResult{
        Content: []ContentBlock{{Type: "text", Text: result.Stdout}},
    }, nil
}
```

**Routing path:**

```
LLM calls bash
  → agent checks tools.sandboxed
  → bash is in sandboxed list
  → agent resolves sandbox.provider ("local", "docker", etc.)
  → agent calls provider.Execute(ctx, command, opts)
  → provider returns Result
  → agent converts to ToolResult
  → agent returns to LLM
```

## Installation Mechanism

Default plugins are installed differently from third-party extensions because they ship with the binary.

### First-Run Setup

On first `xor` invocation, the agent checks `~/.xor/plugins/` for the default plugin manifest:

```bash
# First run auto-setup:
xor
# → Creates ~/.xor/plugins/
# → Writes default plugin manifest
# → Verifies all core plugins are loadable
# → Prints "xor ready — 4 default plugins loaded"
```

The agent binary has default plugins compiled in via `//go:embed`. On first run, it extracts metadata for user-facing commands but does **not** copy binaries (in-process plugins are already linked).

### Plugin Management Commands

```
xor plugins list                    # List all plugins (default + installed)
xor plugins list --type sandbox     # Filter by type
xor plugins list --status active    # Filter by status
xor plugins list --verbose          # Show capabilities and tools

xor plugins install <name>         # Install a plugin from registry
xor plugins install <path>         # Install from local .xor-plugin archive
xor plugins remove <name>          # Uninstall
xor plugins update <name>          # Update to latest version

xor plugins enable <name>          # Enable a disabled plugin
xor plugins disable <name>         # Disable without uninstalling

xor plugins status <name>          # Show detailed plugin status
xor plugins info <name>            # Show plugin metadata
```

### Ship Integration

When building a binary with `xor ship`, default plugins are included automatically. The `--include-plugins` flag controls which non-core plugins to bundle:

```bash
# Ship with all default plugins (always)
xor ship --profile secure-coding --output ./dist/

# Ship with additional third-party plugins
xor ship --profile secure-coding \
  --include-plugins vuln-scan,code-review \
  --output ./dist/

# Ship with only core plugins (exclude speculative ones)
xor ship --profile minimal --core-only \
  --output ./dist/
```

During ship, the build pipeline:
1. Compiles all non-bundled extension plugins into standalone binaries
2. Generates `//go:embed` directives for plugin metadata
3. Links in-process plugins (tools-edit, sandbox-local, session-store, compaction) directly
4. Includes the plugin manifest in the final binary

## Plugin Directory Structure

Plugins are stored and organized under `~/.xor/plugins/`:

```
~/.xor/plugins/
├── manifest.yaml                  # Plugin registry — lists all plugins and their state
├── registry/                      # Plugin source registry cache
│   ├── sandbox-docker.yaml        # Registry entry for → go.mod + source
│   └── vuln-scan.yaml
├── user/                          # User-installed plugins
│   ├── vuln-scan/
│   │   ├── go.mod
│   │   ├── main.go
│   │   └── icon.png               # Optional plugin icon
│   └── code-review/
│       ├── go.mod
│       └── main.go
└── cache/                         # Compiled plugin binaries (gitignored)
    ├── sandbox-docker              # Compiled binary
    ├── vuln-scan
    └── code-review
```

Default (built-in) plugins do not have directories under `~/.xor/plugins/`. They are compiled into the agent binary. The manifest records them for status reporting:

```yaml
# ~/.xor/plugins/manifest.yaml
plugins:
  - name: sandbox-local
    type: sandbox
    source: builtin
    status: active
    version: 1.0.0
    priority: core
  - name: tools-edit
    type: tool
    source: builtin
    status: active
    version: 1.0.0
    priority: core
  - name: tools-bash
    type: tool
    source: builtin
    status: active
    version: 1.0.0
    priority: core
  - name: session-store
    type: hook
    source: builtin
    status: active
    version: 1.0.0
    priority: core
  - name: compaction
    type: hook
    source: builtin
    status: active
    version: 1.0.0
    priority: core
  - name: sandbox-docker
    type: sandbox
    source: registry
    status: disabled
    version: 1.0.0
    priority: optional
  - name: vuln-scan
    type: tool
    source: user
    status: active
    version: 2.1.0
    priority: optional
```

## Profile Plugin Referencing

Profiles reference plugins by name in two places:

### 1. Tool Plugins via `tools.extensions`

Tool plugins are listed in the `tools.extensions` array to register their tools:

```yaml
tools:
  builtin: [read, write, edit, grep, find, ls]   # from tools-edit
  sandboxed: [bash]                                # from tools-bash
  extensions: [vuln-scan, code-review]             # user tool plugins
```

### 2. Sandbox Plugins via `sandbox.provider`

Sandbox providers are selected by name:

```yaml
sandbox:
  provider: local          # references sandbox-local plugin
  config:
    timeout: 30
```

### 3. Hook Plugins via `hooks`

Hook plugins are listed explicitly:

```yaml
hooks:
  - session-store
  - compaction
  - custom-preflight
```

### 4. Extension-Specific Config

Any plugin can receive configuration from the profile's `extensions` block:

```yaml
extensions:
  sandbox-docker:
    autoReload: true            # rebuild on source change
    config:
      image: "ubuntu:22.04"     # per-plugin config passed at Initialize
  vuln-scan:
    autoReload: true
    config:
      severity: high
      exclude: ["vendor/"]
```

### Resolution Order

When the agent resolves a plugin reference in a profile:

1. Check **built-in** plugins (compiled into binary)
2. Check **`~/.xor/plugins/user/`** directory (user-installed)
3. Check **`.xor/plugins/`** (project-local, not yet defined)
4. If not found: print error and offer to install from registry

Built-in plugins always have the lowest priority and can be overridden by user-installed plugins with the same name.

## Plugin Lifecycle

Every plugin (default or user-installed) follows the same lifecycle state machine:

```mermaid
flowchart TD
    LOAD[LOAD] --> INIT[INIT] --> READY[READY] --> SHUTDOWN[SHUTDOWN]
```

### Phase Details

#### 1. LOAD

Triggered when:
- Agent starts and reads the profile
- Profile references a plugin by name
- User runs `xor plugins enable <name>`

Actions:
- Agent resolves plugin source (built-in / user / registry / project)
- For subprocess plugins: locates or compiles the binary
- Verifies plugin metadata (version, type, dependencies)
- Transitions to INIT

```go
type LoadResult struct {
    Name    string
    Type    PluginType    // sandbox, tool, hook, command, render
    Source  PluginSource  // builtin, user, registry, project
    Binary  string        // path to compiled binary (empty for in-process)
    Status  PluginStatus  // loaded, pending_init
}
```

#### 2. INIT

Triggered immediately after LOAD.

Actions:
- For subprocess plugins: agent spawns the binary, sends `initialize` message
- For in-process plugins: agent calls `Init(context.Context, config) error`
- Plugin responds with capabilities (type, name, tools, hooks, sandbox capabilities)
- Agent registers the plugin's tools/hooks/sandbox-provider in its registry
- On failure: plugin transitions to ERROR state, agent logs error and continues

**Initialize handshake (subprocess):**

```json
// Agent → Plugin
{
    "id": "init-1",
    "method": "initialize",
    "params": {
        "protocolVersion": "2026-06-02",
        "config": {
            "timeout": 30,
            "network": "none"
        }
    }
}

// Plugin → Agent
{
    "id": "init-1",
    "result": {
        "capabilities": {
            "type": "sandbox",
            "sandbox": {
                "name": "local",
                "capabilities": { "network": "full", "platforms": ["linux", "darwin", "windows"] }
            }
        }
    }
}
```

**Initialize for in-process plugins:**

```go
func (p *LocalSandboxProvider) Init(ctx context.Context, cfg map[string]any) error {
    timeout, _ := cfg["timeout"].(float64)
    p.defaultTimeout = int(timeout)
    return nil
}
```

#### 3. READY

The steady state. Plugin handles requests:

- **Tool plugins:** Agent dispatches `tools/call` → plugin returns results
- **Hook plugins:** Agent fires hook events → plugin processes and returns
- **Sandbox plugins:** Agent dispatches `sandbox/execute` → plugin runs command and returns result

Plugins remain in READY until:
- Agent session ends → SHUTDOWN
- Source files change → RELOAD (back to LOAD)
- Error or crash → ERROR state (agent attempts restart)

#### 4. SHUTDOWN

Triggered when:
- Agent session ends (`xor` exits, session completes)
- Plugin is disabled (`xor plugins disable <name>`)
- Plugin is being replaced during hot reload

Actions:
- For subprocess plugins: agent sends `shutdown` message, waits for graceful exit (SIGTERM with 5s timeout, then SIGKILL)
- For in-process plugins: agent calls `Shutdown(ctx) error`
- Agent removes plugin from registry
- Resources cleaned up (temp files, connections)

```json
// Agent → Plugin
{
    "id": "shutdown-1",
    "method": "shutdown"
}
```

### Error Recovery

| Error | Behavior |
|-------|----------|
| Plugin binary not found | Log warning, skip plugin, continue |
| Init handshake timeout (10s) | Terminate subprocess, skip, log error |
| Plugin crashes mid-request | Automatic restart (max 3 attempts), back off exponentially |
| Compilation failure | Report error in TUI, keep old binary running |
| Version incompatibility | Log error, suggest `xor plugins update <name>` |

### Hot Reload

When a plugin's source files change, the agent detects the change and triggers a reload cycle:

```
READY → SHUTDOWN → LOAD → INIT → READY
```

Detection mechanism:
- **In-process plugins:** Not hot-reloadable (must recompile the agent)
- **Subprocess plugins:** `fsnotify` watcher on `~/.xor/plugins/<name>/*.go`
- **Default plugins:** Not hot-reloadable (compiled into binary — use `xor ship`)

### Lifecycle Diagram with Error States

```mermaid
stateDiagram-v2
    [*] --> LOAD: Agent identifies plugin from profile
    LOAD --> INIT: binary located and resolved
    INIT --> READY: handshake complete
    READY --> SHUTDOWN: session ends
    SHUTDOWN --> [*]: process terminated
    READY --> LOAD: hot reload (source changed)
    READY --> ERROR: crash or error
    ERROR --> LOAD: retry (max 3 attempts)
    ERROR --> [*]: max retries exceeded
```

## References

- [[xor-plugin-sandbox-provider]] — Sandbox provider extension interface and routing
- [[xor-extension-system]] — Extension framework and subprocess protocol
- [[xor-tool-system]] — Tool interface, built-in tools, and execution
- [[xor-profiles]] — Profile schema with plugin referencing
- [[xor-sandbox-integration]] — Legacy embedded gVisor design
- [[xor-ship-system]] — Ship pipeline for plugin bundling
- [[xor-agent-loop]] — Agent harness and session lifecycle
