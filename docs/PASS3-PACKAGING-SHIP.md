# Pass 3 Review: Packaging, TUI, Extensions & Ship Workflow

> **Status:** Design review based on merged implementation plan (`docs/IMPLEMENTATION-PLAN.md`) + existing wiki concepts (`xor-profiles`, `xor-ship-system`, `xor-extension-system`, `xor-configuration`, `xor-plugin-sandbox-architecture`, `xor-default-plugins`).
>
> **Date:** 2026-06-04 | **Reviewer:** xor build analysis

---

## Table of Contents

1. [Directory Layout & Precedence Rules](#1-directory-layout--precedence-rules)
2. [Config Resolution Pipeline (4-Layer)](#2-config-resolution-pipeline-4-layer)
3. [Profile System: Merge & Precedence](#3-profile-system-merge--precedence)
4. [Extension Discovery & Storage](#4-extension-discovery--storage)
5. [Skills, Themes & Sessions Storage](#5-skills-themes--sessions-storage)
6. [TUI ↔ Agent Integration Design](#6-tui--agent-integration-design)
7. [Ship Pipeline: Full Step Sequence](#7-ship-pipeline-full-step-sequence)
8. [Extension Embedding Strategy](#8-extension-embedding-strategy)
9. [Profile Baking & Binary Generation](#9-profile-baking--binary-generation)
10. [Cross-Compilation & Binary Sizing](#10-cross-compilation--binary-sizing)
11. [Config Precedence Summary Table](#11-config-precedence-summary-table)
12. [Open Questions & Recommendations](#12-open-questions--recommendations)

---

## 1. Directory Layout & Precedence Rules

### 1.1 Global Directories (`~/.xor/`)

```
~/.xor/
├── config.yaml              # Global user config (overrides built-in defaults)
├── profiles/
│   ├── default.yaml         # Built-in default (embedded, copied here if not present)
│   ├── secure-coding.yaml   # User-created profiles
│   ├── data-science.yaml
│   └── minimal.yaml
├── extensions/
│   ├── code-review/         # Extension source tree
│   │   ├── main.go
│   │   ├── go.mod
│   │   └── go.sum
│   └── vuln-scan/
│       ├── main.go
│       ├── go.mod
│       └── go.sum
├── cache/
│   ├── extensions/          # Compiled extension binaries (cached after build)
│   │   ├── code-review@v1.0.0
│   │   └── vuln-scan@v1.2.0
│   └── oci/                 # OCI image cache (sandbox rootfs)
│       └── alpine@sha256...
├── sessions/
│   └── <encoded-cwd-path>/  # Session storage organized by working directory
│       ├── <session-id>.jsonl
│       └── <session-id>.jsonl
├── skills/
│   ├── SKILL.md
│   ├── code-analysis/
│   │   └── SKILL.md
│   └── path-finder/
│       └── SKILL.md
└── themes/
    ├── default.json
    ├── dark-monokai.json
    └── nord.json
```

### 1.2 Project-Local Directories (`.xor/`)

```
.xor/                         # Project root (alongside .git/ or project root)
├── config.yaml               # Project-local config (overrides global)
├── profiles/
│   └── team-ci.yaml          # Team-shared profiles
├── extensions/
│   └── internal-tool/        # Project-specific extensions
│       ├── main.go
│       └── go.mod
├── skills/
│   └── project-conventions/  # Project-specific skills
│       └── SKILL.md
└── themes/
    └── brand.json            # Project-specific theme
```

### 1.3 Xor Installation Directory (`/usr/local/lib/xor/` or Xor root)

This directory exists **only when xor is installed system-wide** (not built via `xor ship`). It contains default extensions, built-in profiles, and shared assets.

```
/usr/local/lib/xor/
├── profiles/
│   ├── default.yaml          # Reference copy of the default profile
│   └── minimal.yaml
├── extensions/               # Bundled default extension binaries
│   ├── sandbox-local@v1.0.0
│   └── sandbox-docker@v1.0.0
└── themes/
    ├── default.json
    └── dark-monokai.json
```

### 1.4 Shipped Binary Internal Layout

When `xor ship` creates a standalone binary, all assets are embedded via `//go:embed`. The runtime extracts them to a temporary cache on first run.

```
Single binary (my-agent)            ~15–80 MB
├── Compiled Go runtime
├── Profile YAML (embedded profile)  ~1 KB
├── Extension binaries               ~5–10 MB each
├── runsc binary (Linux only)        ~30 MB
├── OCI rootfs (alpine)              ~5 MB
└── Vendor themes                    ~few KB
```

---

## 2. Config Resolution Pipeline (4-Layer)

### 2.1 Layer Order (Lowest → Highest)

```
Layer 1: Built-in defaults   → compiled into xor binary
Layer 2: Global config       → ~/.xor/config.yaml
Layer 3: Project config      → .xor/config.yaml (CWD walk up)
Layer 4: CLI flags           → -p, --model, --provider, --thinking, etc.
```

### 2.2 Project Config Discovery Walk

```
1. Start at cwd
2. Check .xor/config.yaml
3. If not found, check parent directory
4. Repeat up to filesystem root
5. Stop at git repo root (if .git found, don't go further)
6. Also check .xor/profiles/*.yaml alongside each .xor/config.yaml
```

### 2.3 Merge Semantics

```
Layer 1 (built-in)  ──→ base defaults
Layer 2 (global)    ──→ deep-merge onto Layer 1
Layer 3 (project)   ──→ deep-merge onto Layer 2
Layer 4 (CLI flags) ──→ deep-merge onto Layer 3 (flags are strongest)

Merge rules:
- Scalars:      higher layer wins
- Lists:        higher layer replaces parent (no auto-merge)
- Maps:         deep-merged, higher layer keys win
- Absent keys:  inherited from lower layer
- Null values:  explicitly unset a key from a lower layer
```

### 2.4 Runtime Application

The merged `Config` struct is fed to `PlanFromConfig(cfg, flags)` which produces a `BuildPlan` containing:

```go
type BuildPlan struct {
    ProviderOpts []ProviderOption       // for provider constructors
    AgentOpts    []AgentOption          // for NewAgent()
    ToolOpts     ToolSetConfig          // for RegisterAllTools()
    ExtOpts      []ExtensionOption      // for NewExtensionManager()
    SessionOpts  []SessionOption        // for SessionStore
    Mode         RunMode                // which mode to dispatch
}
```

No config struct is passed further — it's converted at the composition root (xor-cli/main.go) into typed constructor arguments. This enforces the DI principle that every dependency is explicit.

---

## 3. Profile System: Merge & Precedence

### 3.1 Profile Discovery Order

```
1. Built-in profile    → compiled into xor binary via //go:embed
2. Global profiles     → ~/.xor/profiles/*.yaml
3. Project profiles    → .xor/profiles/*.yaml
4. CLI --profile flag  → selected from any of the above layers
5. Composite profile   → --profile a,b,c  (left-to-right merge)
```

### 3.2 Profile Resolution Algorithm

```go
func resolveProfile(name string) (*Profile, error) {
    // 1. Check built-in profiles first (embedded in binary)
    if p := findEmbedded(name); p != nil {
        return p, nil
    }

    // 2. Check project-local profiles
    if p := findProjectProfile(name); p != nil {
        return resolveExtends(p)  // walk extends chain
    }

    // 3. Check global profiles
    if p := findGlobalProfile(name); p != nil {
        return resolveExtends(p)
    }

    return nil, fmt.Errorf("profile %q not found", name)
}

func resolveExtends(p *Profile) (*Profile, error) {
    if p.Extends == "" {
        return p, nil
    }
    parent, err := resolveProfile(p.Extends)
    if err != nil {
        return nil, fmt.Errorf("profile %q extends %q: %w", p.Name, p.Extends, err)
    }
    return deepMerge(parent, p), nil
}
```

### 3.3 Composite Profiles (Runtime Layering)

```bash
xor --profile default,secure-coding,team-ci
```

This merges three profiles left-to-right:
1. `default` → base
2. `secure-coding` → merges on top (extends handled per-profile)
3. `team-ci` → merges on top

Each profile's `extends` chain is resolved individually **before** the composite merge. This means `secure-coding` extends `hardened` which extends `default` — the `extends` is resolved inside `resolveProfile`, and the resulting flattened profile participates in the composite merge.

### 3.4 Ship Profile Resolution

When `xor ship --profile <name>` runs:
1. Profile is resolved using the same `resolveProfile()` algorithm
2. The **flattened** profile (after resolving extends chain) is embedded
3. The embedded profile becomes the default for the shipped binary
4. The shipped binary still accepts `--profile` at runtime to select a different profile from disk

---

## 4. Extension Discovery & Storage

### 4.1 Extension Source Locations

| Scope | Path | Priority | Example |
|-------|------|----------|---------|
| System-wide | `/usr/local/lib/xor/extensions/` | Lowest (bundled) | sandbox-local, sandbox-docker |
| Global user | `~/.xor/extensions/<name>/` | Medium | code-review, vuln-scan |
| Project | `.xor/extensions/<name>/` | Highest | internal-audit |

### 4.2 Extension Compilation Cache

Extensions are compiled Go programs. The build result is cached to avoid recompilation:

```
~/.xor/cache/extensions/
├── code-review@v1.0.0           # Compiled binary
├── code-review@v1.0.0.hash      # SHA256 of source tree (for invalidation)
└── vuln-scan@v1.2.0
```

**Cache key:** SHA256 of all source files in the extension directory + go.sum. On source change, the hash mismatches and the extension is recompiled.

### 4.3 Extension Discovery Algorithm

```go
func discoverExtensions(ctx context.Context, cfg *Config) ([]ExtensionSource, error) {
    var sources []ExtensionSource

    // 1. Built-in (embedded) — only in shipped binaries
    sources = append(sources, listEmbeddedExtensions()...)

    // 2. System-wide (Xor installation dir)
    sources = append(sources, listDir("/usr/local/lib/xor/extensions/")...)

    // 3. Global user
    sources = append(sources, listDir(expandPath("~/.xor/extensions/"))...)

    // 4. Project-local (walk up from CWD)
    sources = append(sources, listProjectExtensions(cfg.Cwd)...)

    return sources, nil
}
```

### 4.4 Extension Loading at Runtime

```go
type ExtensionConfig struct {
    ExtensionsDir string   // root for extension sources
    CacheDir      string   // ~/.xor/cache/extensions/
    AutoReload    bool     // fsnotify watcher for dev mode
}

// ExtensionManager receives ToolRegistry at construction
func NewExtensionManager(registry ToolRegistry, extCfg ExtensionConfig, opts ...ExtensionOption) (*ExtensionManager, error)
```

**Load sequence:**
1. Read all extension source directories
2. For each source: check cache (hash match → reuse binary; mismatch → recompile)
3. Spawn subprocess: `exec.Command(cachedBinary)`
4. JSONL handshake (initialize → register tools)
5. Register tools in injected ToolRegistry
6. Start lifecycle goroutines (stdin writer, stdout reader, health monitor)

### 4.5 Development vs Ship Mode

| Aspect | Development (`xor run`) | Ship (`xor ship`) |
|--------|------------------------|-------------------|
| Extension location | Source directories on disk | Compiled binaries embedded |
| Build timing | On startup, cached | During ship, pre-compiled |
| Hot-reload | fsnotify watcher | N/A (binary is final) |
| Debugging | Direct stderr, logs | Stderr goes to agent |
| Modification | Edit source → auto-reload | Edit → re-ship |

---

## 5. Skills, Themes & Sessions Storage

### 5.1 Skills Discovery

| Scope | Path | Purpose |
|-------|------|---------|
| System | `/usr/local/lib/xor/skills/` | Bundled skills (shipped with xor) |
| Global | `~/.xor/skills/`, `~/.agents/skills/` | User's own skills |
| Project | `.xor/skills/`, `.agents/skills/` | Team/project skills |

**Discovery walk:** The same parent-walk algorithm as config — start at CWD, walk up to git root.

**SKILL.md format:** Standard agent skills markdown. Loaded by `SkillLoader` and injected into the system prompt via progressive disclosure.

### 5.2 Themes

| Scope | Path | Priority |
|-------|------|----------|
| Built-in | Embedded via `//go:embed` | Lowest |
| System | `/usr/local/lib/xor/themes/` | Low |
| Global | `~/.xor/themes/*.json` | Medium |
| Project | `.xor/themes/*.json` | Highest |
| CLI flag | `--theme <name>` | Runtime |

### 5.3 Session Storage

```
~/.xor/sessions/
└── <encoded-cwd-path>/        # URL-encoded absolute path (e.g., home+user+project)
    ├── <uuid>.jsonl           # Each session is a JSONL file
    ├── <uuid>.jsonl
    └── index.yaml             # Optional index for quick listing
```

**Terse format:** JSONL lines with minimal metadata:

```jsonl
{"id":"abc123","parentId":null,"role":"user","content":"hello","ts":"2026-06-04T10:00:00Z"}
{"id":"abc124","parentId":"abc123","role":"assistant","content":[{"type":"text","text":"Hi!"}],"usage":{"in":15,"out":5},"ts":"2026-06-04T10:00:02Z"}
```

---

## 6. TUI ↔ Agent Integration Design

### 6.1 Architecture

```
┌──────────────────────────────────────────────────────────────────┐
│                    TUI goroutine (Bubble Tea)                     │
│                                                                   │
│  - Owns the screen via tea.Program                                │
│  - Listens on AgentOutputCh for streaming render events          │
│  - Sends user input wrapped in tea.Cmd → AgentCmd                │
│  - On quit → cancel root context                                 │
│                                                                   │
│  Key files:                                                       │
│  ├── tui/app.go          → Top-level Model, Update(), View()     │
│  ├── tui/agent_cmd.go    → tea.Cmd wrappers for agent bridge     │
│  ├── tui/editor.go       → Input editor (multi-line, @-complete) │
│  ├── tui/messages.go     → Render messages with glamour          │
│  ├── tui/footer.go       → cwd, model, tokens, cost, thinking%   │
│  ├── tui/thinking.go     → Thinking indicator / animated border  │
│  └── tui/autocomplete.go → @-file fuzzy finder + /-commands      │
└───────────────┬──────────────────────────────────────────────────┘
                │ AgentCmd(input) tea.Cmd
                │ AgentOutputCh ← StreamEvent
                ▼
┌──────────────────────────────────────────────────────────────────┐
│                   Agent goroutine (event loop)                    │
│                                                                   │
│  - select over 5 channels (inputCh, streamCh, toolResultCh,      │
│    compactCh, extReadyCh)                                         │
│  - Pushes StreamEvent onto AgentOutputCh for TUI consumption     │
│  - AgentState via atomic.Int32 (lock-free reads from TUI footer) │
└──────────────────────────────────────────────────────────────────┘
```

### 6.2 Bridge Implementation

```go
// tui/agent_cmd.go

// AgentCmd wraps agent.Prompt() as a tea.Cmd for Bubble Tea.
// This is how user input enters the agent.
func AgentCmd(agent *xoragent.Agent, input string) tea.Cmd {
    return func() tea.Msg {
        ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
        defer cancel()

        response, err := agent.Prompt(ctx, input)
        if err != nil {
            return AgentResponseMsg{Err: err}
        }
        return AgentResponseMsg{Response: response}
    }
}

// For streaming, the agent pushes StreamEvent onto AgentOutputCh.
// A goroutine in the TUI calls program.Send(StreamEventMsg{...})
// to inject events into Bubble Tea's message loop.

type StreamEventMsg struct {
    Event xorllm.StreamEvent
}

type AgentResponseMsg struct {
    Response *xorllm.Response
    Err      error
}

type AgentStateMsg struct {
    State xoragent.AgentState  // for footer updates
}
```

### 6.3 State Polling (Lock-Free)

The TUI footer reads `agent.State()` — which returns `atomic.LoadInt32()` — on each render tick. No mutex needed. The render tick is driven by Bubble Tea's `tea.Tick` or by `StreamEventMsg` arrival.

### 6.4 Shutdown Sequence

```
1. User presses Ctrl+C / Esc → tea.Program.Quit()
2. Bubble Tea returns from Run()
3. main() cancels root context
4. LifecycleGroup.Shutdown() runs:
   a. Agent.Stop() → drain tool pool, flush session
   b. ExtensionManager.Stop() → SIGTERM subprocesses (1s grace → SIGKILL)
   c. SessionStore.Close() → fsync
```

---

## 7. Ship Pipeline: Full Step Sequence

### 7.1 Pipeline Diagram

```
┌─────────────────────────────────────────────────────────────────────────┐
│                      xor ship --profile <name>                           │
├─────────────────────────────────────────────────────────────────────────┤
│                                                                          │
│  Step 1: Parse CLI                                                      │
│   ├── Flags: --profile, --target, --output, --compress, --no-sandbox    │
│   └── Validate: profile exists, targets are valid                       │
│                                                                          │
│  Step 2: Resolve Profile                                                │
│   ├── resolveProfile(name) → follow extends chain → deep-merge          │
│   ├── Read extensions list from profile                                 │
│   ├── Read sandbox config from profile                                  │
│   └── Output: flattened *Profile                                        │
│                                                                          │
│  Step 3: Compile Extensions                                             │
│   ├── For each extension in profile.extensions:                         │
│   │   ├── Discover source directory                                     │
│   │   ├── go build -o <cache>/<name>@<hash>                             │
│   │   ├── GOOS/GOARCH = target (cross-compile for remote targets)       │
│   │   └── Hash source tree for cache                                    │
│   └── Output: list of compiled extension paths                          │
│                                                                          │
│  Step 4: Resolve Sandbox Assets                                         │
│   ├── If sandbox.mode == "gvisor":                                      │
│   │   ├── Embed runsc binary for each Linux target                      │
│   │   └── Download/already-cached OCI rootfs                            │
│   └── If no-sandbox: skip runsc, skip rootfs                            │
│                                                                          │
│  Step 5: Pull OCI Images (optional)                                     │
│   ├── For each --cache-image flag:                                      │
│   │   ├── crane.Pull(image)                                             │
│   │   ├── Flatten to tar.gz                                             │
│   │   └── Cache in ~/.xor/cache/oci/                                    │
│   └── For sandbox defaultImage: same process                            │
│                                                                          │
│  Step 6: Generate Go Source                                              │
│   ├── Create temp directory: ~/.xor/ship/<profile>-<timestamp>/         │
│   ├── Initialize Go module: go mod init github.com/ship/<name>          │
│   ├── Generate main.go with //go:embed directives                      │
│   ├── Generate embed_profiles.go (profile YAML)                        │
│   ├── Generate embed_extensions.go (extension binaries)                │
│   ├── Generate embed_sandbox.go (runsc + rootfs)                       │
│   └── Copy xor dependency (go.mod replace directive)                   │
│                                                                          │
│  Step 7: Compile Binary                                                 │
│   ├── GOOS=<target> GOARCH=<arch> go build -o <output>/<name>          │
│   ├── -ldflags="-s -w" (strip debug info)                              │
│   └── -trimpath (remove build paths)                                   │
│                                                                          │
│  Step 8: (Optional) UPX Compression                                    │
│   ├── upx --best --lzma <output>/<name>                                │
│   └── (requires upx installed on build machine)                        │
│                                                                          │
│  Step 9: Cleanup                                                        │
│   ├── Remove temp generation directory                                  │
│   ├── Print success: binary size, targets, embedded assets             │
│   └── Output summary                                                     │
│                                                                          │
└─────────────────────────────────────────────────────────────────────────┘
```

### 7.2 Ship Flag Reference

```bash
# Required
xor ship --profile <name>           # Profile to bake in

# Common
xor ship --profile secure-coding --output ./dist/my-agent
xor ship --profile default --target linux/amd64,linux/arm64

# All flags
--profile       string    Profile name (required)
--output        string    Output path or directory (default: "./dist/<name>")
--target        string    GOOS/GOARCH targets, comma-separated (default: host)
--compress      bool      Apply UPX compression (default: false)
--no-sandbox    bool      Exclude runsc + rootfs (default: false)
--cache-image   []string  Pre-cache OCI images in binary
--extension     []string  Additional extensions to include (overrides profile)
--verbose       bool      Verbose build output (default: false)
--version       string    Version string to embed (default: dev)
```

### 7.3 Output Structure

```
./dist/
├── my-agent-linux-amd64          # ~45 MB (with runsc + rootfs)
├── my-agent-linux-arm64          # ~45 MB
├── my-agent-darwin-amd64         # ~15 MB (no runsc)
└── my-agent-windows-amd64.exe    # ~15 MB (no runsc)
```

If `--output` is a single path (no `/` at end, no glob pattern), only one binary is produced for the host target.

---

## 8. Extension Embedding Strategy

### 8.1 How Extensions Are Embedded

At ship time, each extension is compiled into a standalone binary (targeting the desired GOOS/GOARCH). The compiled binary is embedded into the final agent binary via `//go:embed`.

**Generated file:** `embed_extensions.go`

```go
package main

import (
    "embed"
    "path/filepath"
    "runtime"
)

//go:embed extensions/*
var extensionsFS embed.FS

func embeddedExtensions() map[string][]byte {
    m := make(map[string][]byte)

    entries, _ := extensionsFS.ReadDir("extensions")
    for _, entry := range entries {
        name := entry.Name()
        data, _ := extensionsFS.ReadFile(filepath.Join("extensions", name))
        m[name] = data
    }

    return m
}
```

The `extensions/` directory in the source tree is populated by the ship pipeline **before** compilation:

```
~/.xor/ship/secure-coding-20260604/
├── main.go
├── go.mod
├── go.sum
├── extensions/                       # populated by ship step 3
│   ├── code-review                   # compiled binary from code-review extension
│   └── vuln-scan                    # compiled binary from vuln-scan extension
├── embed_extensions.go              # //go:embed extensions/*
├── profile.yaml                     # flattened profile
├── embed_profile.go                 # //go:embed profile.yaml
├── rootfs.tar.gz                    # (if sandbox enabled)
├── runsc-linux-amd64                # (if sandbox enabled)
└── embed_sandbox.go                 # //go:embed runsc-* rootfs.tar.gz
```

### 8.2 Runtime Extraction

At startup, the shipped binary extracts embedded extensions to a temp directory:

```go
func (m *ExtensionManager) extractEmbedded() error {
    for name, binary := range embeddedExtensions() {
        cachePath := filepath.Join(m.cacheDir, "ship-extracted", name)
        os.WriteFile(cachePath, binary, 0755)
        // Register as ready to spawn
        m.registerEmbedded(name, cachePath)
    }
    return nil
}
```

The extraction happens once. The binary is then spawned as a subprocess, same as a dev-mode extension.

### 8.3 Cross-Compilation for Extensions

Extensions are Go programs. They cross-compile with the same GOOS/GOARCH as the target:

```go
func compileExtension(srcDir, output string, goos, goarch string) error {
    cmd := exec.Command("go", "build",
        "-o", output,
        "-ldflags=-s -w",
        "-trimpath",
        ".")
    cmd.Dir = srcDir
    cmd.Env = append(os.Environ(),
        "GOOS="+goos,
        "GOARCH="+goarch,
        "CGO_ENABLED=0",
    )
    return cmd.Run()
}
```

### 8.4 Extension Versioning

Each extension directory must contain a `go.mod` with a version. The version is used as:

1. Cache key (combined with SHA256 hash)
2. Embedded binary filename (`<name>@<version>`)
3. Log/reporting

---

## 9. Profile Baking & Binary Generation

### 9.1 Profile Flattening

Before embedding, the profile is **flattened** — all `extends` chains are resolved and the result is deep-merged into a single YAML document. The flattened profile is what gets embedded.

```go
func flattenProfile(name string) (*Profile, error) {
    p, err := resolveProfile(name)          // follows extends chain
    if err != nil {
        return nil, err
    }

    // Remove extends field — it's already resolved
    p.Extends = ""
    return p, nil
}
```

### 9.2 Generated main.go

```go
package main

import (
    "context"
    "fmt"
    "os"
    "os/signal"
    "syscall"

    xorcli "github.com/earendil-works/xor/xor-cli"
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
    ctx, cancel := signal.NotifyContext(
        context.Background(),
        os.Interrupt,
        syscall.SIGTERM,
    )
    defer cancel()

    opts := []xorcli.Option{
        xorcli.WithEmbeddedProfile(profileYAML),
        xorcli.WithEmbeddedExtensions(extensionsFS),
    }

    if len(runscAMD64) > 0 {
        opts = append(opts, xorcli.WithEmbeddedRunsc(runscAMD64, "linux/amd64"))
    }
    if len(runscARM64) > 0 {
        opts = append(opts, xorcli.WithEmbeddedRunsc(runscARM64, "linux/arm64"))
    }
    if len(rootfs) > 0 {
        opts = append(opts, xorcli.WithEmbeddedRootfs(rootfs))
    }

    if err := xorcli.Run(ctx, opts...); err != nil {
        fmt.Fprintf(os.Stderr, "error: %v\n", err)
        os.Exit(1)
    }
}
```

### 9.3 Ship Profile Use Cases

```bash
# 1. Ship a minimal agent (no sandbox, no extensions)
xor ship --profile minimal --no-sandbox --output ./dist/micro-agent
# → ~15 MB

# 2. Ship a secure coding agent for CI (Linux only)
xor ship --profile secure-coding --target linux/amd64 --compress
# → ~35 MB compressed

# 3. Ship a data science agent with pre-cached images
xor ship --profile data-science \
    --cache-image python:3.12 \
    --cache-image pytorch:latest \
    --output ./dist/ds-agent
# → ~150 MB (large due to OCI images)

# 4. Ship multi-architecture for distribution
xor ship --profile default \
    --target linux/amd64,linux/arm64,darwin/amd64,darwin/arm64 \
    --output ./dist/release/
# → 4 binaries in ./dist/release/
```

---

## 10. Cross-Compilation & Binary Sizing

### 10.1 Target-Aware Embedding

The ship pipeline is smart about which assets to embed per target:

| Target | runsc | OCI Rootfs | macOS Sandbox | Binary Size |
|--------|-------|------------|---------------|-------------|
| `linux/amd64` | ✅ runsc-linux-amd64 | ✅ alpine.tar.gz | N/A | ~45 MB |
| `linux/arm64` | ✅ runsc-linux-arm64 | ✅ alpine.tar.gz | N/A | ~45 MB |
| `darwin/amd64` | ❌ | ❌ | N/A | ~15 MB |
| `darwin/arm64` | ❌ | ❌ | N/A | ~15 MB |
| `windows/amd64` | ❌ | ❌ | N/A | ~15 MB |

### 10.2 Binary Size Budget

| Component | Size | Notes |
|-----------|------|-------|
| Go runtime + xor agent | ~15 MB | Compiled, stripped (-s -w) |
| Profile YAML | ~1 KB | Negligible |
| Per extension binary | ~5–10 MB | Go subprocess binary |
| runsc | ~30 MB | gVisor OCI runtime |
| OCI rootfs (alpine) | ~5 MB | Squashed tar.gz |
| Extra cached images | varies | Per --cache-image |

**Target sizes:**
- No sandbox, no extensions: **~15 MB**
- With sandbox (Linux): **~45 MB**
- With sandbox + 2 extensions (Linux): **~55–65 MB**
- After UPX --best --lzma: **~40–60% smaller** (~20–30 MB)

### 10.3 Compression Impact

```
Component        Before UPX    After UPX --best --lzma
Xor agent        15 MB         5-7 MB
runsc            30 MB         12-15 MB
Rootfs           5 MB          3 MB
Extension        8 MB          3 MB
─────────────────────────────────────────────
Total            58 MB         23-28 MB
```

---

## 11. Config Precedence Summary Table

### 11.1 Full Resolution Table

| Setting | Layer 1 (Built-In) | Layer 2 (~/.xor/) | Layer 3 (.xor/) | Layer 4 (CLI) |
|---------|-------------------|--------------------|-----------------|---------------|
| Config YAML | `xor binary embedded` | `~/.xor/config.yaml` | `.xor/config.yaml` | `--provider`, `--model`, etc. |
| Profiles | `embedded/*.yaml` | `~/.xor/profiles/*.yaml` | `.xor/profiles/*.yaml` | `--profile <name>` |
| Extensions | `/usr/local/lib/xor/extensions/` | `~/.xor/extensions/<name>/` | `.xor/extensions/<name>/` | `--extension <path>` |
| Extension cache | — | `~/.xor/cache/extensions/` | — | — |
| Skills | `/usr/local/lib/xor/skills/` | `~/.xor/skills/` + `~/.agents/skills/` | `.xor/skills/` + `.agents/skills/` | `--skill <path>` |
| Themes | `embedded/*.json` | `~/.xor/themes/*.json` | `.xor/themes/*.json` | `--theme <name>` |
| Sessions | — | `~/.xor/sessions/` | — | `--session <id>` |
| OCI cache | — | `~/.xor/cache/oci/` | — | — |
| Ship cache | — | `~/.xor/ship/` (temp gen) | — | — |

### 11.2 Override Strength

```
CLI Flag                → strongest
Project Config          → ↓
Project Profile         → ↓ (composite merge)
Global Config           → ↓
Global Profile          → ↓ (composite merge)
Built-in Profile        → ↓ (composite merge)
Built-in Defaults       → weakest
```

### 11.3 Immutable vs Mutable Assets

| Asset | Ship Binary | Dev Setup |
|-------|-------------|-----------|
| Profile YAML | Embedded (immutable runtime) | On-disk edit + reload |
| Extension source | Compiled at ship time | On-disk edit + hot-reload |
| Extension binary | Embedded (immutable runtime) | Cached in `~/.xor/cache/extensions/` |
| runsc | Embedded (immutable) | System install |
| OCI rootfs | Embedded (immutable) | Cached in `~/.xor/cache/oci/` |
| Skills | On-disk lookup | On-disk lookup |
| Sessions | On-disk (recreated) | On-disk |
| Themes | Embedded (default) + on-disk override | On-disk edit |

---

## 12. Open Questions & Recommendations

### 12.1 Open Questions

| # | Question | Impact | Recommendation |
|---|----------|--------|---------------|
| 1 | **Extension version pinning:** Should profiles pin extension versions (like lockfiles)? | Reproducible builds | Add `extensions.<name>.version` field to profiles; store lockfile in `.xor/extensions.lock` |
| 2 | **Multi-target extension compilation:** Should all extensions compile for all targets? | Binary size, build time | Fail fast if an extension has platform-specific code; require `//go:build` tags per target |
| 3 | **OCFS in shipped binary:** Should the shipped OCI rootfs be writable? | Sandbox security | Yes — the rootfs is copied to a temp dir on first run; the embedded copy stays pristine |
| 4 | **Profile versioning in shipped binary:** Can users override the embedded profile at runtime? | Flexibility | Yes — on-disk profiles take priority; the embedded profile is the fallback |
| 5 | **Shared ship cache:** Should `~/.xor/ship/` be cleaned up automatically? | Disk usage | Yes — GC ships older than 7 days on `xor ship` startup |
| 6 | **TUI state after compaction:** How does the TUI render compacted messages? | UX | Show a "Session compacted — N messages summarized" banner; previous messages collapsed |
| 7 | **Cobra adoption threshold:** Implementation plan says "start with FlagSet; adopt Cobra if subcommand parsing gets awkward." With `xor ship` having 9+ flags, has it? | Code quality | Yes — ship subcommand has enough flags to warrant Cobra. Adopt Cobra in Phase 10. |
| 8 | **Extension SDK package location:** Where does the `api.Serve()` SDK live? | Module paths | Propose: `xor-agent/xorapi/` subpackage imported by extensions as `xoragent/xorapi` |

### 12.2 Recommendations

**R1: Ship Pipeline as a BuildPlan Extension**
The ship pipeline in §7 should be implemented as a **profile-aware BuildPlan** rather than a separate CLI subcommand. Specifically, `xor-cli/profiles/ship.go` should reuse `PlanFromConfig()` — the same function used for runtime — but substitute embedded asset sources for runtime asset sources. This ensures config → options mapping is identical between dev and ship modes.

**R2: Adopt Cobra for Subcommand Parsing**
With `xor ship` having 9+ flags (profile, output, target, compress, no-sandbox, cache-image, extension, verbose, version), the implementation plan's Cobra threshold has been crossed. Cobra should be adopted in Phase 10 for: `xor ship`, `xor session`, `xor profile`, and the root command's `--flag` parsing. The original FlagSet approach remains valid for simple flags (`-p`, `--model`) but subcommands benefit from Cobra's help generation, completion, and flag hierarchy.

**R3: Lockfile for Extension Versions**
Add `extensions.lock` to the profile ecosystem. When a profile's extensions are resolved during ship, the exact versions (git commit hash + build hash) should be recorded. This enables:
- Reproducible builds: `xor ship --from-lockfile`
- Audit trail: which extension version went into which binary
- Cache invalidation: source change → lock mismatch → recompile

**R4: Shared `xorapi` Package**
Define the extension SDK in `xor-agent/xorapi/` (or `xor-agent/extension/api/`) so extensions import from the same module path as the agent. The SDK should provide:
- `api.Serve(ext *Extension)` — JSONL protocol handler
- `api.Context` — exec, readfile, fetch, log capabilities
- Request correlation (pending map) is handled by the client side in `xor-agent/extension/client.go`

**R5: TUI ↔ Agent State Bridge Test**
The `atomic.Int32` AgentState should have a dedicated test file (`tui/agent_cmd_test.go`) that verifies:
- State transitions are visible to TUI (no stale reads)
- Concurrent Prompt() + foot render doesn't race
- Shutdown from TUI drains correctly

**R6: Ship Binary Self-Test**
Shipped binaries should include a `--self-test` flag that runs on first invocation:
1. Extract embedded extensions to temp dir
2. Verify each extension binary runs and responds to initialize
3. Verify runsc binary exists (if sandbox mode)
4. Run a short provider connectivity test
5. Report passed/failed
6. Exit cleanly (don't keep extracted files)

This ensures the shipped binary works on the target machine before any real work begins.

---

## Appendix A: File Map (Updated from IMPLEMENTATION-PLAN.md §3)

Files added by this packaging/ship design (beyond the merged plan):

| File | Module | Purpose |
|------|--------|---------|
| `xor-cli/profiles/ship.go` | xor-cli | Ship pipeline orchestration (Step 1–9) |
| `xor-cli/profiles/loader.go` | xor-cli | Profile discovery (built-in → global → project) |
| `xor-cli/profiles/profile.go` | xor-cli | Profile struct + deep-merge logic |
| `xor-cli/profiles/lock.go` | xor-cli | Extension lockfile management (R3) |
| `xor-cli/options.go` | xor-cli | `xorcli.Option` type + `WithEmbeddedProfile()`, `WithEmbeddedExtensions()`, etc. |
| `xor-cli/self_test.go` | xor-cli | `--self-test` flag for shipped binaries (R6) |
| `xor-agent/extension/cache.go` | xor-agent | Extension compilation cache (hash + binary) |
| `xor-agent/extension/discovery.go` | xor-agent | Multi-directory extension discovery |
| `xor-agent/extension/embed.go` | xor-agent | Embedded extension extraction at runtime |
| `xor-agent/extension/api/` | xor-agent | Extension SDK: `api.Serve()`, `api.Context` (R4) |
| `xor-cli/tui/agent_cmd_test.go` | xor-cli | TUI ↔ Agent bridge concurrency tests (R5) |
| `docs/SHIP-COMMANDS.md` | docs | User-facing `xor ship` command documentation |

---

## Appendix B: Ship Pipeline Checklist

```
[ ] Step 1: Parse CLI flags (--profile, --target, --output, etc.)
[ ] Step 2: Resolve profile (follow extends chain → deep-merge → flatten)
[ ] Step 3: Compile extensions (go build for each, cache by hash)
[ ] Step 4: Resolve sandbox assets (runsc + rootfs per target)
[ ] Step 5: Pull OCI images (optional --cache-image)
[ ] Step 6: Generate Go source tree (main.go + embed files)
[ ] Step 7: Compile binary (go build with GOOS/GOARCH)
[ ] Step 8: UPX compression (optional --compress)
[ ] Step 9: Cleanup (remove temp dir, print summary)
[ ] Step 10: Self-test verification (shipped binary --self-test)
```
