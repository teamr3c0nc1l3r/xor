# Xor: Final Implementation Plan

> **Synthesis of Pass 1 (first-cut), Pass 2 (DI + goroutines + libraries), and Pass 3 (TUI + extensions + ship/config).**
>
> Date: 2026-06-04 | Status: Planning (pre-implementation)

---

## Table of Contents

1. [Go Workspace & Module Structure](#1-go-workspace--module-structure)
2. [Implementation Order (Phased Roadmap)](#2-implementation-order-phased-roadmap)
3. [Library & Dependency Table](#3-library--dependency-table)
4. [Dependency Injection Wiring](#4-dependency-injection-wiring)
5. [Concurrency & Goroutine Model](#5-concurrency--goroutine-model)
6. [TUI Architecture (Bubble Tea)](#6-tui-architecture-bubble-tea)
7. [Extension System](#7-extension-system)
8. [Directory Layout & Config Precedence](#8-directory-layout--config-precedence)
9. [Ship Pipeline](#9-ship-pipeline)
10. [Key Open Questions & Decisions](#10-key-open-questions--decisions)

---

## 1. Go Workspace & Module Structure

### 1.1 Layout

```
xor/
├── go.work                      # Go workspace (go 1.24)
│
├── xor-llm/                     # Core LLM library — zero external deps
│   ├── go.mod                   # module github.com/earendil-works/xor/xor-llm
│   ├── types.go                 # ContentBlock, Message, Request, Response, Role, Usage
│   ├── provider.go              # Provider interface, ProviderRegistry (interface)
│   ├── thinking.go              # ThinkingConfig, ThinkingLevel, level maps
│   ├── model.go                 # Model struct, Cost struct
│   ├── model_registry.go        # ModelRegistry (interface), bundled models
│   ├── token/
│   │   └── counter.go           # Optional token estimator
│   ├── util/
│   │   └── uuid.go              # crypto/rand UUID v4 (no dep)
│   ├── anthropic/
│   │   ├── provider.go          # Anthropic Messages API provider
│   │   ├── converter.go         # Xor types ↔ Anthropic types
│   │   └── thinking.go          # Thinking level → budget mapping
│   ├── openai/
│   │   ├── provider.go          # OpenAI Responses API provider
│   │   └── converter.go
│   └── google/
│       ├── provider.go          # Google Gemini provider
│       └── converter.go
│
├── xor-agent/                   # Agent framework — depends on xor-llm
│   ├── go.mod                   # module github.com/earendil-works/xor/xor-agent
│   ├── agent.go                 # Agent struct: event loop, Prompt(), Shutdown()
│   ├── agent_option.go          # AgentOption type + WithXxx() functional constructors
│   ├── lifecycle.go             # Lifecycle interface, LifecycleGroup
│   ├── system_prompt.go         # SystemPrompt builder
│   ├── config.go                # AgentConfig, ToolSetConfig
│   ├── compaction.go            # Compaction logic (trigger, summarize, replace)
│   ├── compaction_watcher.go    # Background compaction goroutine
│   ├── hooks.go                 # Hook types, HookRegistry (interface)
│   ├── session/
│   │   ├── session.go           # Session struct, SessionID type
│   │   ├── store.go             # SessionStore interface (Turso/sql DB)
│   │   ├── store_turso.go       # Turso implementation (database/sql)
│   │   ├── store_jsonl.go       # JSONL export/backup implementation
│   │   ├── entry.go             # Entry types
│   │   └── tree.go              # id/parentId tree traversal
│   ├── tools/
│   │   ├── tool.go              # ToolDefinition, AgentTool, ToolResult, ToolExecuteFn
│   │   ├── registry.go          # ToolRegistry (interface) with Register/Unregister/Get/List
│   │   ├── toolset.go           # RegisterAllTools(registry, ToolSetConfig)
│   │   ├── operations.go        # Operations interfaces (ReadOps, WriteOps, BashOps, etc.)
│   │   ├── truncation.go        # Truncation engine
│   │   ├── diff.go              # Edit diff engine (gotextdiff)
│   │   ├── worker_pool.go       # Bounded semaphore goroutine pool
│   │   ├── mutation_queue.go    # Per-file serial execution queue
│   │   ├── path.go              # Path utilities
│   │   ├── read.go              # NewReadTool(ops ReadOperations)
│   │   ├── write.go             # NewWriteTool(ops WriteOperations)
│   │   ├── edit.go              # NewEditTool(ops EditOperations)
│   │   ├── bash.go              # NewBashTool(ops BashOperations)
│   │   ├── grep.go              # NewGrepTool(ops GrepOperations)
│   │   ├── find.go              # NewFindTool(ops FindOperations)
│   │   └── ls.go                # NewLsTool(ops LsOperations)
│   ├── extension/               # Extension subsystem (13 files + 1 schema)
│   │   ├── types.go             # ExtensionType, ManagedExtension, ExtensionCapabilities
│   │   ├── manager.go           # ExtensionManager — lifecycle, StartAll, Shutdown, Reload
│   │   ├── client.go            # Capnp Client — RPC transport via pipe, sync.Map for capability dispatch
│   │   ├── capnp/
│   │   │   └── protocol.capnp   # Capn Proto schema file
│   │   ├── discovery.go         # 3-tier discovery (project → user → ship-embedded)
│   │   ├── build.go             # compile(), CompileError, cache management
│   │   ├── ship.go              # Ship embedding, ShipPlan, code generation
│   │   ├── goroutines.go        # writeStdinLoop, readStdoutLoop, healthMonitor, GoRecovered
│   │   ├── watcher.go           # fsnotify hot-reload per extension
│   │   └── embed.go             # Runtime extraction of ship-embedded extensions
│   ├── skills/
│   │   ├── skill.go             # Skill struct
│   │   └── loader.go            # SkillLoader (discovery, injection)
│   └── sandbox/
│       ├── provider.go          # SandboxProvider interface
│       ├── local.go             # LocalProvider (direct os/exec)
│       └── router.go            # Tool routing (sandboxed vs direct)
│
├── xor-extension/               # Extension SDK — zero external deps, no xor imports
│   ├── go.mod                   # module github.com/earendil-works/xor/xor-extension
│   └── sdk/
│       ├── serve.go             # Serve(ext *Extension) — Capnp RPC server on pipe
│       ├── extension.go         # Extension, Tool, Hook, Command structs
│       ├── context.go           # Context with Exec(), ReadFile(), Fetch(), Log(), Progress() — Capnp capability call
│       ├── protocol.go          # capnp client/server bootstrap
│       └── result.go            # TextResult, JSONResult, ErrorResult, MultiResult
│
├── xor-cli/                     # CLI layer — depends on xor-agent
│   ├── go.mod                   # module github.com/earendil-works/xor/xor-cli
│   ├── main.go                  # Entry point, signal-aware LifecycleGroup dispatch
│   ├── options.go               # xorcli.Option (WithEmbeddedProfile/Extensions/Runsc/Rootfs)
│   ├── self_test.go             # --self-test flag for shipped binaries
│   ├── flags.go                 # CLIFlags struct + ParseFlags()
│   ├── config.go                # Config struct + LoadConfig() (4-layer resolution)
│   ├── build_plan.go            # BuildPlan struct + PlanFromConfig()
│   ├── theme.go                 # Theme loading/rendering
│   ├── retry.go                 # Exponential backoff retry
│   ├── message_queue.go         # Steering + follow-up queue
│   ├── config/
│   │   └── options_builder.go   # Config → constructor options mapping
│   ├── modes/
│   │   ├── interactive.go       # TUI mode entry
│   │   ├── print.go             # Prompt → response → exit
│   │   ├── json.go              # Events as JSON lines
│   │   └── rpc.go               # JSONL stdin/stdout protocol
│   ├── tui/                     # Bubble Tea TUI (18 files, 6 subdirectories)
│   │   ├── app.go, app_init.go, model.go, msg.go, constants.go
│   │   ├── agent_cmd.go, agent_bridge.go
│   │   ├── editor/              (5 files)
│   │   ├── view/                (5 files)
│   │   ├── messages/            (5 files)
│   │   ├── commands/            (3 files)
│   │   ├── overlay/             (3 files)
│   │   └── theme.go
│   └── profiles/
│       ├── profile.go           # Profile struct, deep-merge, extends resolution
│       ├── loader.go            # Profile discovery (builtin → global → project)
│       ├── lock.go              # Extension lockfile management
│       └── ship.go              # Ship pipeline (9 steps)
│
└── xortest/                     # Internal test utilities
    ├── mock_provider.go         # MockProvider for agent tests
    └── mock_ops.go              # MockReadOps, MockWriteOps, MockBashOps
```

### 1.2 Module Dependency Graph

| Module | Import Path | Depends On |
|--------|-------------|------------|
| `xor-llm` | `github.com/earendil-works/xor/xor-llm` | stdlib only |
| `xor-agent` | `github.com/earendil-works/xor/xor-agent` | `xor-llm` |
| `xor-extension` | `github.com/earendil-works/xor/xor-extension` | stdlib only (zero external deps) |
| `xor-cli` | `github.com/earendil-works/xor/xor-cli` | `xor-agent` (+ transitive xor-llm) |
| `xortest` | `github.com/earendil-works/xor/xortest` | `xor-llm`, `xor-agent` |

### 1.3 Key Design Decisions

- **`xor-extension` is a separate workspace module**, not a subpackage of `xor-agent`. Extensions import `github.com/earendil-works/xor/xor-extension/sdk` without pulling agent or LLM code. This keeps extension binaries small and avoids module dependency version conflicts.
- **All modules target Go 1.24** for `iter` seq, `clear()` built-in, `slices`/`maps` stdlib packages.
- **No cgo** anywhere — all dependencies are pure Go.
- **`xortest` is an internal module** (not exported) for shared test mocks.

---

## 2. Implementation Order (Phased Roadmap)

### 2.1 Dependency Graph

```
Phase 1 ──────────────────────────────────────────────
  xor-llm types       ← no deps
  xor-llm provider    ← depends on types
  xor-llm thinking    ← depends on types
  xor-llm model       ← depends on types
  xor-llm registry    ← depends on model
  xor-llm uuid        ← no deps

Phase 2 ──────────────────────────────────────────────
  xor-llm/anthropic/  ← depends on provider + types
  xor-llm/token/      ← depends on types (optional)

Phase 3 ──────────────────────────────────────────────
  xor-agent lifecycle  ← no xor deps (interface + LifecycleGroup)
  xor-agent options    ← depends on types
  xor-agent agent      ← depends on Provider, Request/Response
  xor-agent system_prompt ← depends on types
  xor-agent session/   ← depends on types
  xor-agent compaction ← depends on session + agent

Phase 4 ──────────────────────────────────────────────
  xor-agent tools/    ← depends on types + lifecycle
  xor-agent compaction_watcher ← depends on agent

Phase 5 ──────────────────────────────────────────────
  xor-agent hooks     ← depends on types
  xor-agent skills/   ← depends on agent + types
  xor-agent sandbox/  ← depends on tools + agent
  xor-agent extension/ (12 files)
  xor-extension/sdk/  (5 files)

Phase 6 ──────────────────────────────────────────────
  xor-cli flags       ← no xor deps
  xor-cli config      ← depends on AgentConfig
  xor-cli build_plan  ← depends on config + options
  xor-cli main.go     ← depends on xor-agent
  xor-cli/print       ← depends on xor-agent

Phase 7 ──────────────────────────────────────────────
  xor-cli theme       ← depends on types
  xor-cli profiles/   ← depends on config
  xor-cli tui/        (18 files, 6 subdirectories)
  xor-cli/interactive ← depends on TUI + agent

Phase 8 ──────────────────────────────────────────────
  xor-cli retry       ← depends on provider errors
  xor-cli queue       ← depends on agent
  xor-cli/json, rpc   ← depends on agent
  xor-cli options     ← xorcli.Option types
  xor-cli self_test   ← depends on options

Phase 9 ──────────────────────────────────────────────
  xor-llm/openai/     ← depends on provider
  xor-llm/google/     ← depends on provider
  xor-cli/profiles/ship  ← 9-step pipeline
  Cobra adoption for xor ship

Phase 10 ─────────────────────────────────────────────
  E2E tests, docs, CI, release automation
```

### 2.2 Phase Timeline

| Phase | Title | Duration | Key Deliverable |
|-------|-------|----------|-----------------|
| 1 | Foundation | Weeks 1-2 | `go.work`, xor-llm types, Provider interface, Anthropic provider, LifecycleGroup |
| 2 | Agent Loop Core | Weeks 2-3 | Agent struct, event loop, Prompt(), Shutdown(), SessionStore, MockProvider |
| 3 | Tool System + Concurrency | Weeks 3-4 | 7 tools, ToolRegistry, worker pool, mutation queue, compaction watcher |
| 4 | CLI — Print Mode | Weeks 4-5 | Flags, 4-layer config, BuildPlan, `xor -p "hello"` working |
| 5 | Sessions + Compaction + Extensions | Weeks 5-6 | Tree navigation, compaction, hooks, skills, sandbox, extension system, SDK |
| 6 | Profiles + Retry | Weeks 6-7 | Profile extends/deep-merge, lockfile, retry, message queue |
| 7 | TUI Basics | Weeks 7-9 | 18-file TUI package, slash commands, streaming output, overlays |
| 8 | Ship Pipeline | Weeks 8-9 | 9-step ship flow, code generation, `xor ship --profile minimal` |
| 9 | More Providers + RPC | Weeks 9-10 | OpenAI, Gemini, RPC/JSON modes, Cobra for `xor ship` |
| 10 | Integration + Polish | Weeks 10-11 | Full E2E tests, docs, CI, release automation |

**Critical path** to first working `xor -p "hello"`:
```
types.go → provider.go → thinking.go → model.go → model_registry.go
  → lifecycle.go → agent_option.go → agent.go → system_prompt.go
  → session/ → tools/ → toolset.go
  → flags.go → config.go → build_plan.go → modes/print.go → main.go
```

Estimated: **6-8 weeks** to first working print mode.

---

## 3. Library & Dependency Table

### 3.1 Final Library Table

| Library | Import Path | Purpose | Phase | CGO? |
|---------|-------------|---------|-------|------|
| **YAML v3** | `gopkg.in/yaml.v3` | Config/profile parsing | 1 | Pure Go |
| **Bubble Tea** | `github.com/charmbracelet/bubbletea` | TUI framework | 7 | Pure Go |
| **Bubbles** | `github.com/charmbracelet/bubbles` | TUI widgets (textarea, viewport, spinner, list) | 7 | Pure Go |
| **Lip Gloss** | `github.com/charmbracelet/lipgloss` | Style definitions | 7 | Pure Go |
| **Glamour** | `github.com/charmbracelet/glamour` | Markdown rendering | 7 | Pure Go |
| **Chroma** | `github.com/alecthomas/chroma/v2` | Syntax highlighting (transitive via glamour) | 7 | Pure Go |
| **Go Diff** | `github.com/hexops/gotextdiff` | Unified diff for edit tool | 4 | Pure Go |
| **Fsnotify** | `github.com/fsnotify/fsnotify` | Hot-reload extensions + themes | 5 | Pure Go |
| **Capn Proto** | `capnproto.org/go/capnp/v3` | Extension RPC protocol, zero-copy serialization | 5 | Pure Go |
| **Capn Proto RPC** | `capnproto.org/go/capnp/v3/rpc` | RPC transport for extension communication | 5 | Pure Go |
| **Turso Database** | `turso.tech/database/tursogo` | Embedded local SQL database for session storage, MVCC, no cgo | 5 | Pure Go (purego FFI) |
| **errgroup** | `golang.org/x/sync/errgroup` | Goroutine pool with error propagation | 3 | Pure Go |
| **singleflight** | `golang.org/x/sync/singleflight` | Deduplicate concurrent file reads | 4 | Pure Go |
| **multierr** | `go.uber.org/multierr` | Aggregate multiple errors | 3 | Pure Go |

### 3.2 Cobra Adoption Decision

| Decision | Rationale |
|----------|-----------|
| **Start with `flag.FlagSet`** for Phases 1-8 | Simpler initial setup for `-p`, `--model`, `--provider` |
| **Adopt Cobra in Phase 9** | `xor ship` has 9+ flags — Cobra provides help generation, shell completion, subcommand hierarchy |

### 3.3 Libraries NOT Chosen

| Avoided Lib | Why | Alternative |
|-------------|-----|-------------|
| `google/uuid` | <40 lines with `crypto/rand`; saves a dependency | `xor-llm/util/uuid.go` |
| `tiktoken-go` | Provider API returns token counts; local estimate is optional | Provider API response |
| `go-diff/sergi` | Heavy; gotextdiff is cleaner | `hexops/gotextdiff` |
| Viper | Heavy for 4-layer config | Custom YAML + override logic |
| Provider SDKs (anthropic-sdk-go, openai-go) | Avoid cgo/versioning pain | Raw `net/http` |
| Wire (DI framework) | Explicit constructors are sufficient | Manual wiring in `main.go` |
| `sync.Mutex` for state | Lock-free reads for TUI footer | `atomic.Int32` |

### 3.4 CGO Audit

**All chosen libraries are pure Go — zero cgo required.** This satisfies xor's requirement to minimize cgo and use pure Go libraries.

- **Turso Database** uses `purego` FFI (Go's pure-Go FFI library) to interface with libsql, avoiding cgo entirely.
- **All other libraries** are pure Go with no native code dependencies.

### 3.5 UUID Utility (built-in, no dependency)

```go
// xor-llm/util/uuid.go
func NewUUID() string {
    b := make([]byte, 16)
    rand.Read(b)
    b[6] = (b[6] & 0x0f) | 0x40   // UUID v4
    b[8] = (b[8] & 0x3f) | 0x80
    return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
```

---

## 4. Dependency Injection Wiring

### 4.1 Philosophy

**Explicit constructors, no global state, no frameworks.** Required dependencies are typed parameters; optional config uses functional options.

```go
// GOOD — required deps are typed params
func NewAgent(provider xorllm.Provider, opts ...AgentOption) (*Agent, error)

// BAD — opaque monolithic struct
func NewAgent(provider xorllm.Provider, opts AgentOptions) *Agent
```

### 4.2 Constructor Signatures for Every Major Component

```go
// === xor-llm ===
func NewProviderRegistry(providers ...Provider) ProviderRegistry
func NewModelRegistry(models ...Model) ModelRegistry

func anthropic.NewProvider(cfg anthropic.Config) xorllm.Provider
func openai.NewProvider(cfg openai.Config) xorllm.Provider
func google.NewProvider(cfg google.Config) xorllm.Provider

// === xor-agent ===
func NewLifecycleGroup() *LifecycleGroup
func (g *LifecycleGroup) Add(lc Lifecycle)
func (g *LifecycleGroup) StartAll(ctx context.Context) error
func (g *LifecycleGroup) Shutdown(ctx context.Context) error

// AgentOption: functional option pattern
type AgentOption func(*agentConfig) error
func WithModel(model xorllm.Model) AgentOption
func WithTools(registry ToolRegistry) AgentOption
func WithSession(sess *Session, store SessionStore) AgentOption
func WithHooks(registry HookRegistry) AgentOption
func WithSandbox(sandbox SandboxProvider) AgentOption
func WithCompactionConfig(cfg CompactionConfig) AgentOption
func WithLifecycleGroup(lg *LifecycleGroup) AgentOption

func NewAgent(provider xorllm.Provider, opts ...AgentOption) (*Agent, error)
func (a *Agent) Prompt(ctx context.Context, input string) (*xorllm.Response, error)
func (a *Agent) Shutdown(ctx context.Context) error

// Tool system
func NewToolRegistry() ToolRegistry   // Register/Unregister/Get/GetAll
func RegisterAllTools(registry ToolRegistry, cfg ToolSetConfig) error

// Operations interfaces (injected into tools, not globals)
type ReadOperations interface {
    ReadFile(absolutePath string) ([]byte, error)
    Access(absolutePath string) error
    DetectImageMimeType(absolutePath string) (string, error)
}
type WriteOperations interface {
    WriteFile(absolutePath string, content string) error
    Mkdir(dir string) error
}
type EditOperations interface {
    ReadFile(absolutePath string) ([]byte, error)
    WriteFile(absolutePath string, content string) error
    Access(absolutePath string) error
}
type BashOperations interface {
    Exec(command string, cwd string, opts ExecOptions) ExecResult
}
type FindOperations interface {
    Exists(absolutePath string) (bool, error)
    Glob(pattern string, cwd string, opts GlobOptions) ([]string, error)
}
type GrepOperations interface { ... }
type LsOperations interface { ... }

func NewReadTool(ops ReadOperations) ToolDefinition
func NewWriteTool(ops WriteOperations) ToolDefinition
func NewEditTool(ops EditOperations) ToolDefinition
func NewBashTool(ops BashOperations) ToolDefinition

// Extension system
func NewExtensionManager(registry ToolRegistry, cfg ExtensionConfig, opts ...ExtensionOption) (*ExtensionManager, error)
func (m *ExtensionManager) StartAll(ctx context.Context) error
func (m *ExtensionManager) Shutdown(ctx context.Context) error
func (m *ExtensionManager) Reload(ctx context.Context, name string) error

// Session store — primary store is Turso, JSONL for export/backup
func NewTursoStore(dbPath string) (SessionStore, error)
func (s *TursoStore) Create(cwd string) (*Session, error)
func (s *TursoStore) Open(path string) (*Session, error)
func (s *TursoStore) Save(session *Session) error

func NewJSONLStore(dir string) SessionStore
func (s *JSONLStore) Create(cwd string) (*Session, error)
func (s *JSONLStore) Open(path string) (*Session, error)
func (s *JSONLStore) Save(session *Session) error
func ExportToJSONL(s *Session, w io.Writer) error   // Turso → JSONL for human readability

// === xor-cli ===
func ParseFlags(args []string) (*CLIFlags, error)
func LoadConfig(cwd string, flags *CLIFlags) (*Config, error)
func PlanFromConfig(cfg *Config, flags *CLIFlags) (*BuildPlan, error)

func NewProfile(name string) *Profile
func resolveProfile(name string) (*Profile, error)

type xorcli.Option func(*opts)
func WithEmbeddedProfile(yaml string) Option
func WithEmbeddedExtensions(fs embed.FS) Option
func WithEmbeddedRunsc(binary []byte, platform string) Option
func WithEmbeddedRootfs(tarGz []byte) Option
```

### 4.3 Composition Root (main.go Wiring)

```go
// xor-cli/main.go
func run(ctx context.Context) (err error) {
    ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
    defer cancel()

    // 1. Parse flags & load config (4-layer merge)
    flags, _ := ParseFlags(os.Args[1:])
    cfg, _ := LoadConfig(getCwd(flags), flags)
    plan, _ := PlanFromConfig(cfg, flags)

    // 2. Provider (compile-time switch — no registry lookup)
    provider := resolveProvider(cfg, plan)
    modelReg := xorllm.NewModelRegistry(bundledModels...)
    model, _ := modelReg.Resolve(cfg.Model)

    // 3. Tools — inject operations implementations
    toolReg := xoragent.NewToolRegistry()
    RegisterAllTools(toolReg, plan.ToolOpts)

    // 4. Session — Turso as primary store, JSONL for export
    var store xoragent.SessionStore
    var sess *xoragent.Session
    if !flags.NoSession {
        store, _ = session.NewTursoStore(filepath.Join(cfg.Session.Dir, "sessions.db"))
        sess, _ = resolveSession(store, flags, getCwd(flags))
    }

    // 5. Lifecycle group
    lifecycle := xoragent.NewLifecycleGroup()

    // 6. Extensions — inject ToolRegistry
    extMan := extension.NewExtensionManager(toolReg,
        extension.ExtConfig{ExtensionsDir: getExtDir(cfg)},
    )
    lifecycle.Add(extMan)

    // 7. Agent
    agent, _ := xoragent.NewAgent(provider,
        xoragent.WithModel(*model),
        xoragent.WithTools(toolReg),
        xoragent.WithSession(sess, store),
    )
    lifecycle.Add(agent)

    // 8. Start lifecycle
    lifecycle.StartAll(ctx)

    // 9. Dispatch mode
    err = dispatchMode(ctx, flags, agent)

    // 10. Graceful shutdown (reverse order)
    shutdownCtx, shutdownCancel := context.WithTimeout(ctx, 10*time.Second)
    defer shutdownCancel()
    lifecycle.Shutdown(shutdownCtx)
    return err
}
```

### 4.4 Provider Resolution (Compile-Time Switch)

```go
func resolveProvider(cfg *Config, plan *BuildPlan) (xorllm.Provider, error) {
    switch cfg.Provider {
    case "anthropic":
        return anthropic.NewProvider(anthropic.Config{
            APIKey: cfg.Providers["anthropic"].APIKey,
        }), nil
    case "openai":
        return openai.NewProvider(openai.Config{
            APIKey: cfg.Providers["openai"].APIKey,
        }), nil
    case "google":
        return google.NewProvider(google.Config{
            APIKey: cfg.Providers["google"].APIKey,
        }), nil
    default:
        return nil, fmt.Errorf("unknown provider: %s", cfg.Provider)
    }
}
```

### 4.5 SDK Embeddability (10-Line Demo)

```go
package main

import "github.com/earendil-works/xor/xor-agent"

func main() {
    provider := anthropic.NewProvider(...)
    agent, _ := xoragent.NewAgent(provider,
        xoragent.WithModel(m),
        xoragent.WithTools(reg),
    )
    response, _ := agent.Prompt(ctx, "Hello!")
    fmt.Println(response.Content[0].Text)
}
```

### 4.6 Anti-Pattern Avoidance

| Anti-Pattern | xor Approach |
|-------------|-------------|
| `init()` registration | Constructor functions |
| Package-level `DefaultProvider` | Explicit wiring in `run()` |
| `context.WithValue` for deps | Explicit struct fields in functional options |
| Global service locator | Local registries + compile-time switch |
| `sync.Once` singletons | `NewXxx()` constructors |
| Embedded config structs | Functional options + Validate() |
| Opaque factory functions | Operations interfaces |

---

## 5. Concurrency & Goroutine Model

### 5.1 Architecture Diagram

```
┌────────────────────────────────────────────────────────────────────┐
│                       main goroutine                                │
│  (signal.NotifyContext → LifecycleGroup.StartAll → dispatch)        │
└─────────────┬──────────────────────────────────────────────────────┘
              │
              ▼
┌────────────────────────────────────────────────────────────────────┐
│                TUI goroutine (Bubble Tea tea.Program)                │
│  - Owns the screen                                                  │
│  - Sends input via tea.Cmd → tea.Msg to agent bridge               │
│  - Receives events on AgentOutputCh → program.Send()               │
│  - On quit → cancel root context                                    │
└─────────────┬──────────────┬───────────────────────────────────────┘
              │ AgentInputCh │ AgentOutputCh
              ▼              │
              ┌──────────────▼──────────────────────────────────────┐
              │              Agent goroutine                          │
              │  (single-threaded event loop via select)             │
              │                                                      │
              │  for { select {                                      │
              │    case input := <-inputCh:        → build message   │
              │    case event := <-streamCh:       → accumulate      │
              │    case result := <-toolResultCh:  → add result      │
              │    case msgs := <-compactCh:       → replace msgs    │
              │    case ext := <-extReadyCh:       → register tools  │
              │    case <-ctx.Done():              → flush session   │
              │  }}                                                   │
              └──┬──────────────┬─────────────────────┬─────────────┘
                 │              │                     │
                 ▼              ▼                     ▼
        ┌────────────┐  ┌──────────────┐  ┌──────────────────────┐
        │  streamCh   │  │ toolResultCh │  │ compactCh             │
        │  (16 buf)   │  │ (N buf)      │  │ (1 buf)               │
        └──────┬──────┘  └──────┬───────┘  └──────────┬───────────┘
               │               │                       │
               ▼               ▼                       ▼
        ┌──────────────┐  ┌──────────────┐  ┌──────────────────┐
        │ LLM Provider │  │ Tool Worker  │  │ Compaction       │
        │ goroutine    │  │ Pool         │  │ Watcher          │
        │ (1 per call) │  │ (bounded     │  │ goroutine        │
        └──────────────┘  │  semaphore)  │  │ (tick 50ms)      │
                          │  min(4,CPUs) │  └──────────────────┘
                          └──────┬───────┘
                                 │
                          ┌────────────────┐
                          │ File Mutation  │
                          │ Queue          │
                          │ (per-file chan)│
                          └────────────────┘

              Extension (separate OS processes — Capnp RPC over pipe)
              ┌─────────────────────────────────────────────────────┐
              │  Extension A (subprocess)          Extension B     │
              │  ┌──────────────────┐              ┌──────────────┐│
              │  │  stdin writer    │              │  stdin wr    ││
              │  │  goroutine       │              │  goroutine   ││
              │  │  (Capnp encode)  │              │  (Capnp enc) ││
              │  ├──────────────────┤     ...      ├──────────────┤│
              │  │  stdout reader   │              │  stdout rd   ││
              │  │  goroutine       │              │  goroutine   ││
              │  │  (Capnp decode)  │              │  (Capnp dec) ││
              │  ├──────────────────┤              ├──────────────┤│
              │  │  health monitor  │              │  health mon  ││
              │  │  goroutine       │              │  goroutine   ││
              │  └──────────────────┘              └──────────────┘│
              │  ↗ Capnp RPC over pipe ↖                           │
              │  (bootstrap → capability calls)                    │
              └─────────────────────────────────────────────────────┘

              Agent ↔ Extension: goroutine-level channels (ExtInputCh, ExtResponseCh)
              backed by Capnp RPC frames on stdin/stdout pipes.
```

### 5.2 Channel Specification

| Channel | Direction | Buffer | Producers | Consumer | Purpose |
|---------|-----------|--------|-----------|----------|---------|
| `AgentInputCh` | send-only from TUI | 1 | TUI goroutine | Agent goroutine | User text + signals |
| `AgentOutputCh` | receive-only in TUI | 16 | Agent goroutine | TUI goroutine | Token stream + state |
| `StreamCh` | send-only from provider | 16 | Provider goroutine | Agent goroutine | LLM response tokens |
| `ToolResultCh` | send-only from pool | len(calls) | Tool worker pool | Agent goroutine | Per-tool results |
| `CompactionDoneCh` | send-only from watcher | 1 | Compaction goroutine | Agent goroutine | Compacted message slice |
| `ExtensionReadyCh` | send-only from ext mgr | N | Extension manager | Agent goroutine | New/updated ext tools |
| `ExtInputCh` | per extension | 32 | Client.Call | stdin writer goroutine | Capnp messages to subprocess |
| `ExtResponseCh` | per extension | 32 | stdout reader goroutine | Client.dispatch | Capnp messages from subprocess |

### 5.3 Extension Subprocess — 3 Active Goroutines per Extension

```
Extension A:
  ├── stdin writer goroutine   (reads inputCh, writes Capnp frames to stdin pipe)
  ├── stdout reader goroutine  (reads Capnp frames from stdout pipe, dispatches capabilities)
  ├── health monitor goroutine (reads stderr pipe, sets alive=false on EOF)
  └── hot-reload watcher goroutine (fsnotify, cancel+restart on source change)
```

### 5.4 Concurrency Safety Rules

| Resource | Protection | Rationale |
|----------|-----------|-----------|
| `[]Message` | Single-agent-goroutine access only | No concurrent writes |
| `AgentState` | `atomic.Int32` | Lock-free reads for TUI footer |
| Session store writes | `*Session` methods → file lock | Only one write at a time |
| Tool execution | Bounded semaphore + mutation queue | Parallel-safe same-file edits |
| Extension map | `ExtensionManager.mu` (RWMutex) | Read-heavy, rare mutations |
| Extension pending map | `Client.pending` (`sync.Map`) | Concurrent tool calls per extension |
| Tool results | Channel (processed in agent goroutine) | No shared state on return |

### 5.5 Steady-State Goroutine Count

```
Goroutine               | Count                   | Exit Condition
-------------------------|-------------------------|-------------------------
main                     | 1                       | Return from dispatchMode
TUI (Bubble Tea)         | 1                       | tea.Program.Run returns
Agent event loop         | 1                       | ctx.Done()
LLM provider (per call)  | 1 per Prompt() call     | streamCh closed
Tool worker pool         | min(0, min(4, numCPU))  | All tools done
File mutation (per file) | 1 per active file path  | Queue idle >5s
Compaction watcher       | 1                       | ctx.Done()
Extension stdin writer   | 1 per active extension  | ctx.Done() or process exit
Extension stdout reader  | 1 per active extension  | ctx.Done() or process exit
Extension health monitor | 1 per active extension  | ctx.Done()
Hot-reload watcher       | 1 per active extension  | ctx.Done()
Theme watcher            | 1                       | ctx.Done()

Total steady-state: ~8 goroutines + 4 per extension + N tool workers
```

### 5.6 Shutdown Sequence

```
1. Cancel root context          → signals all ctx.Done() listeners
2. Close TUI (tea.Program.Quit) → stops producing AgentInputCh events
3. Cancel agent context         → agent loop exits
4. Drain tool pool              → wait for running tools (with deadline)
5. Kill extension processes     → SIGTERM → SIGKILL (1s grace)
6. Flush session to disk        → serializes last messages
7. Close session file           → fsync, close
```

This ordering is encoded in `LifecycleGroup.Shutdown()` (reverse-order loop).

### 5.7 Panic Recovery

```go
func GoRecovered(ctx context.Context, fn func() error) <-chan error {
    ch := make(chan error, 1)
    go func() {
        defer close(ch)
        defer func() {
            if r := recover(); r != nil {
                ch <- fmt.Errorf("panic: %v\n%s", r, debug.Stack())
            }
        }()
        ch <- fn()
    }()
    return ch
}
```

Used for: tool pool tasks, extension lifecycle goroutines, compaction watcher, theme watcher.

### 5.8 Capnp Client — Capability Dispatch

```go
func (c *Client) Call(ctx context.Context, method string, params any) (*Response, error) {
    id := c.nextID()
    ch := make(chan *Response, 1)
    c.pending.Store(id, ch)
    defer c.pending.Delete(id)

    // Encode Capnp RPC message to stdin pipe
    msg := c.encodeCall(id, method, params)
    c.inputCh <- msg

    select {
    case resp := <-ch:
        return resp, nil
    case <-ctx.Done():
        return nil, ctx.Err()
    }
}

func (c *Client) dispatch(id string, msg []byte) {
    val, ok := c.pending.Load(id)
    if !ok { return }         // stale or notification
    ch := val.(chan *Response)
    // decode Capnp response → ch <- resp
}
```

---

## 6. TUI Architecture (Bubble Tea)

### 6.1 Package Structure (18 files, 6 subdirectories)

```
xor-cli/tui/
├── app.go                # Top-level Model, Init(), Update(), View()
├── app_init.go           # tea.Program creation, config wiring
├── model.go              # AppModel struct — root model definition
├── msg.go                # All Msg type definitions (30+ types)
├── constants.go          # Key constants (max lines, buffer sizes, timing)
├── agent_cmd.go          # tea.Cmd wrappers: AgentCmd, StreamWatcher, CancelAgent
├── agent_bridge.go       # AgentOutputCh reader goroutine → program.Send()
├── editor/               # Input editor subsystem
│   ├── editor.go         # EditorModel — textarea + completion
│   ├── autocomplete.go   # @-fuzzy finder + /-slash command completion
│   ├── history.go        # ↑/↓ input history ring buffer (cap 200)
│   ├── shell.go          # !/!! shell command execution
│   └── image_paste.go    # Ctrl+V image paste (nice-to-have)
├── view/                 # Layout components
│   ├── main_view.go      # Overall layout: messages + input + footer
│   ├── messages.go       # MessageList rendering
│   ├── footer.go         # FooterBar (git, model, tokens, cost, thinking)
│   ├── thinking.go       # ThinkingIndicator (spinner + level-colored border)
│   └── sidebar.go        # File tree sidebar (overlay/popup)
├── messages/             # Rendering components
│   ├── message_list.go   # MessageListModel — scrollable list
│   ├── markdown.go       # glamour markdown rendering wrapper
│   ├── tool_box.go       # ToolBox (collapsible, color-coded per tool)
│   ├── diff_box.go       # DiffHighlight (green/red/gray per line)
│   └── image_rend.go     # Kitty/iTerm2 image protocol (nice-to-have)
├── commands/             # Command dispatch
│   ├── slash_cmd.go      # SlashCommand discovery + dispatch
│   ├── model_picker.go   # Ctrl+P model cycling
│   └── thinking_picker.go# Shift+Tab thinking level cycling
├── overlay/              # Modal overlays
│   ├── session_picker.go # /resume session picker overlay
│   ├── tree_view.go      # /tree navigation overlay
│   └── help_view.go      # Keybinding help overlay
└── theme.go              # 51→15 token style mapping → lipgloss styles
```

### 6.2 Component Hierarchy

```
tea.Program
└── AppModel (root)
    ├── EditorModel (editor/)
    │   ├── textarea.Model          ← bubbles/textarea
    │   ├── AutocompleteModel       ← @-file + /-command completion
    │   ├── HistoryRing             ← ↑/↓ history (ring buffer, cap 200)
    │   └── ShellHandler            ← !/!! bash processing
    │
    ├── MessageListModel (messages/)
    │   ├── Viewport.Model          ← bubbles/viewport
    │   ├── []MessageEntry          ← ordered rendered messages
    │   │   ├── MarkdownMsg         ← glamour rendered
    │   │   ├── ToolBoxMsg          ← collapsible tool output
    │   │   ├── ThinkingMsg         ← dimmed thinking block
    │   │   ├── DiffMsg             ← diff-highlighted block
    │   │   └── SystemMsg           ← notifications
    │   └── CollapseState           ← per-tool-box toggle
    │
    ├── FooterModel (view/footer.go)
    │   ├── cwd string              ← current working directory
    │   ├── sessionName string
    │   ├── modelName string
    │   ├── tokenUsage TokenUsage
    │   ├── cost float64
    │   ├── thinkingLevel string
    │   ├── gitBranch string
    │   └── agentState AgentState   ← atomic.Int32 read (no lock)
    │
    ├── ThinkingIndicator (view/thinking.go)
    │   ├── spinner.Model
    │   ├── thinkingLevel
    │   └── visible bool
    │
    ├── OverlayManager (overlay/)
    │   ├── activeOverlay Overlay
    │   │   ├── SessionPicker (/resume)
    │   │   ├── TreeView (/tree)
    │   │   └── HelpView (/help)
    │   └── closed chan struct{}
    │
    ├── AgentBridge                 ← connection to xor-agent
    │   ├── inputCh chan<- UserInput
    │   ├── outputCh <-chan StreamEvent
    │   ├── cancelFunc context.CancelFunc
    │   └── state AgentState
    │
    ├── MessageQueue
    │   ├── steering []string       ← queued while agent busy (Enter)
    │   └── followUp []string       ← queued follow-ups (Alt+Enter)
    │
    └── Theme *Theme → AppStyles (15 lipgloss styles)
```

### 6.3 Message Types (30+ Msg types)

```go
// --- Agent Bridge Messages ---
type AgentResponseMsg struct {
    Response *xorllm.Response
    Err      error
}
type StreamTextMsg struct{ Token string }
type StreamToolUseMsg struct{ Call xoragent.ToolCall }
type StreamToolResultMsg struct {
    CallID string
    Result *xoragent.ToolResult
}
type AgentStateMsg struct{ State xoragent.AgentState }
type TokenUsageMsg struct{ Usage xorllm.Usage }
type AgentErrorMsg struct{ Err error }

// --- Editor / Slash Messages ---
type SlashCommandMsg struct {
    Command string
    Args    []string
}
type ExternalEditorResultMsg struct{ Content string }
type ShellOutputMsg struct {
    Command string
    Output  string
    Code    int
}

// --- Queue Messages ---
type QueueSteerMsg struct{ Text string }
type QueueFollowUpMsg struct{ Text string }

// --- Model/Thinking Switch ---
type ModelCycleMsg struct{ Direction int }
type ThinkingCycleMsg struct{ Delta int }

// --- Display Messages ---
type ToggleToolCollapseMsg struct{}
type ToggleThinkingCollapseMsg struct{}
type ToggleHelpMsg struct{}

// --- Overlay Messages ---
type SessionSelectedMsg struct{ ID string }
type TreeSelectMsg struct{ EntryID string }
type ThemeChangedMsg struct{ Theme *Theme }

// --- Size Messages ---
type WindowSizeMsg struct {
    Width  int
    Height int
}
```

### 6.4 Event Flow Patterns

#### Pattern 1: User Input → Agent

```
Keystroke → tea.Program.Send(tea.KeyMsg) → AppModel.Update()
├── Enter (idle)       → AgentCmd(agent, input) → tea.Cmd
├── Enter (streaming)  → append to MessageQueue.steering[]
├── Alt+Enter          → append to MessageQueue.followUp[]
├── Escape (streaming) → CancelAgent()
├── Tab (at @ or /)    → autocomplete.Show()
├── Ctrl+P             → ModelCycleMsg
├── Shift+Tab          → ThinkingCycleMsg
├── Ctrl+G             → OpenExternalEditor()
└── !/!! prefix        → ShellHandler → execute bash
```

#### Pattern 2: Agent → TUI (Streaming)

```
Agent goroutine → AgentOutputCh (buf=16)
  → AgentBridge goroutine (RunOutputBridge)
  → program.Send(StreamEventMsg{...})
  → AppModel.Update()
      ├── StreamTextMsg{Token}        → append to last assistant msg
      ├── StreamToolUseMsg{Call}      → create tool box (pending)
      ├── StreamToolResultMsg{Result} → update tool box
      ├── AgentStateMsg{Thinking}     → show thinking indicator
      ├── AgentStateMsg{Executing}    → show spinner + tool status
      ├── AgentStateMsg{Compacting}   → show compaction banner
      ├── AgentStateMsg{Idle}         → stop spinner, deliver queue
      └── TokenUsageMsg{Usage}        → update footer
```

#### Pattern 3: Queue Delivery

```
AgentState changes to Idle
  → AppModel checks MessageQueue
      ├── steering[] non-empty  → pop → AgentCmd(agent, msg) [no new entry]
      ├── followUp[] non-empty  → pop → AgentCmd(agent, msg) [full turn]
      └── both empty            → return editor focus to user
```

### 6.5 Slash Commands

| Command | Description | Handler |
|---------|-------------|---------|
| `/resume` | Resume a previous session | Opens SessionPicker overlay |
| `/new` | Start a new session | Agent.NewSession() |
| `/fork` | Fork current session branch | Agent.ForkSession() |
| `/tree` | Show session tree navigation | Opens TreeView overlay |
| `/name` | Set session display name | Agent.SetSessionName() |
| `/session` | Show session info (id, cost, msgs) | Agent.SessionInfo() |
| `/compact` | Request compaction | Agent.Compact() |
| `/help` | Show keybindings help | Opens HelpView overlay |
| `/export` | Export session to HTML | Agent.ExportSession() |
| `/model` | Show/switch model | ModelPicker |
| `/clear` | Clear message viewport | Reset MessageList |

### 6.6 TUI↔Agent Bridge

```go
// Wrap agent.Prompt() as a tea.Cmd
func AgentCmd(agent *xoragent.Agent, input string) tea.Cmd {
    return func() tea.Msg {
        response, err := agent.Prompt(context.Background(), input)
        if err != nil { return AgentErrorMsg{Err: err} }
        return AgentResponseMsg{Response: response}
    }
}

// Bridge goroutine: AgentOutputCh → program.Send()
func RunOutputBridge(program *tea.Program, agent *xoragent.Agent) {
    go func() {
        for event := range agent.OutputCh() {
            switch e := event.(type) {
            case xoragent.StreamTokenEvent:
                program.Send(StreamTextMsg{Token: e.Token})
            case xoragent.StateChangeEvent:
                program.Send(AgentStateMsg{State: e.State})
            case xoragent.ToolUseEvent:
                program.Send(StreamToolUseMsg{Call: e.Call})
            case xoragent.ToolResultEvent:
                program.Send(StreamToolResultMsg{CallID: e.CallID, Result: e.Result})
            case xoragent.TokenUsageEvent:
                program.Send(TokenUsageMsg{Usage: e.Usage})
            }
        }
    }()
}
```

### 6.7 Implementation Sequence (14 Steps)

| Step | Files | Phases |
|------|-------|--------|
| 7.1 | `theme.go` | Unit: theme → style mapping |
| 7.2 | `app.go`, `model.go`, `msg.go` | Unit: model init |
| 7.3 | `agent_cmd.go`, `agent_bridge.go` | Integration: mock agent → TUI |
| 7.4 | `editor/editor.go`, `autocomplete.go`, `history.go` | Manual: type, Tab, @ |
| 7.5 | `messages/message_list.go`, `markdown.go` | Unit: rendered markdown |
| 7.6 | `view/footer.go` | Unit: footer string assertion |
| 7.7 | `view/thinking.go` | Visual: thinking state |
| 7.8 | `commands/slash_cmd.go` | Unit: command routing |
| 7.9 | `messages/tool_box.go` | Unit: tool box rendering |
| 7.10 | `overlay/session_picker.go` | Integration: resume flow |
| 7.11 | `view/sidebar.go` | Visual: toggle sidebar |
| 7.12 | `overlay/help_view.go` | Visual: /help |
| 7.13 | `xor-cli/modes/interactive.go` | Integration: TUI mode entry |
| 7.14 | End-to-end: `xor` → TUI → prompt → response | E2E |

---

## 7. Extension System

### 7.1 Architecture Overview

```
┌─────────────────────────────────────────────────────────┐
│               Xor Agent (main process)                   │
│                                                          │
│  ExtensionManager (injected: ToolRegistry)               │
│  ├── 3-tier discovery:                                   │
│  │   .xor/extensions/  →  ~/.xor/extensions/  →  embed  │
│  ├── 3 active + 1 watcher goroutines per extension:     │
│  │   stdin writer (Capnp), stdout reader (Capnp),       │
│  │   health monitor, hot-reload watcher                 │
│  └── On shutdown → SIGTERM → SIGKILL (1s grace)         │
│                                                          │
└─────────────────────────────────────────────────────────┘
                         │ Capnp RPC over pipe (bootstrap → capability calls)
                         ▼
┌─────────────────────────────────────────────────────────┐
│               Extension subprocess (Go binary)           │
│                                                          │
│  func main() {                                          │
│      sdk.Serve(&sdk.Extension{                          │
│          Name: "code-review",                           │
│          Tools: []Tool{...},                            │
│      })                                                 │
│  }                                                      │
│                                                          │
│  SDK (xor-extension/sdk/): zero external deps            │
│  - Capnp RPC listener on pipe (bootstrap + dispatch)    │
│  - Context: Exec, ReadFile, Fetch, Log, Progress        │
│  - Graceful shutdown on pipe EOF                        │
└─────────────────────────────────────────────────────────┘
```

### 7.2 Extension Wire Protocol (Capn Proto RPC — Bootstrap + Capability Model)

Extensions communicate via Cap'n Proto RPC over the subprocess pipe, using the **object capabilities model** — not a JSONL handshake protocol. The bootstrapping sequence is:

1. Agent opens extension subprocess with stdin/stdout pipes (no JSONL framing — raw Capnp RPC frames)
2. Each side creates a Capnp RPC transport via `rpc.NewConn(pipe)`
3. Agent resolves the **bootstrap** `Extension` capability and calls `initialize`
4. Extension resolves the **capability** `Agent` interface to make impure calls back to the host
5. All subsequent tool calls, status updates, and log messages go through typed capability methods, not serialized JSON envelopes

This replaces a JSONL handshake protocol with a schema-typed capability system: no manual message framing, no correlation IDs, no string-based method dispatch.

```capnp
# extension/capnp/protocol.capnp

@0x88e2a4b9c7f10d3f;  # schema ID

using Go = import "go.capnp";

struct InitializeParams {
    protocolVersion  @0 :Text = "xor-2026-06-04";
    agentVersion     @1 :Text = "dev";
    config           @2 :Json = null;
}

struct Capabilities {
    tools       @0 :List(ToolRegistration);
    hooks       @1 :List(Text);
    commands    @2 :List(Text);
    renderTopics @3 :List(Text);
}

struct ToolRegistration {
    name        @0 :Text;
    description @1 :Text;
    schema      @2 :Json;
}

struct ToolCallParams {
    name      @0 :Text;
    arguments @1 :Json;
}

struct ToolResult {
    content @0 :List(ContentPart);
    isError @1 :Bool = false;
}

struct ContentPart {
    union {
        text      @0 :Text;
        json      @1 :Json;
        error     @2 :Text;
        image     @3 :ImageData;
    }
}

struct ImageData {
    mimeType @0 :Text;
    data     @1 :Data;
}

interface Extension {
    initialize @0 (params :InitializeParams) -> (caps :Capabilities);
    toolsCall  @1 (params :ToolCallParams) -> (result :ToolResult);
    shutdown   @2 (reason :Text) -> ();
    serverInfo @3 () -> (version :Text, name :Text);
}

interface Agent {
    exec     @0 (command :Text, cwd :Text, timeout :Float64) -> (stdout :Text, stderr :Text, code :Int32);
    readFile @1 (path :Text) -> (content :Text);
    writeFile @2 (path :Text, content :Text) -> ();
    fetch    @3 (url :Text, headers :List(Header)) -> (status :Int16, body :Text);
    log      @4 (message :Text);
    progress @5 (percent :UInt8, message :Text);
}

struct Header {
    key   @0 :Text;
    value @1 :Text;
}
```

**RPC bootstrap flow:**
1. Agent opens subprocess with stdin/stdout pipes
2. Each side creates a Capnp RPC connection via `rpc.NewConn(pipe)`
3. Agent resolves the `Extension` capability (bootstrap) and calls `initialize`
4. Extension resolves the `Agent` capability to make impure calls back
5. All subsequent tool calls, status updates, and log messages go through capability methods
6. Graceful shutdown via `shutdown` method or pipe close

### 7.3 Method Constants & Error Codes

Methods are defined as ordinals in the Capnp schema (`Extension` interface, ordinals `@0`-`@3`). The agent and SDK use the generated Go types from `capnp/protocol.capnp` — no string-based routing needed.

```go
// Generated by capnp compile from protocol.capnp
// Type-safe method dispatch via interface Implementation

type Extension_Server struct {
    caps Capabilities
}

func (s *Extension_Server) Initialize(ctx context.Context, call Extension_initialize) error {
    params, _ := call.Args()
    // handle initialize
    result, _ := call.AllocResults()
    result.SetCaps(s.caps)
    return nil
}

func (s *Extension_Server) ToolsCall(ctx context.Context, call Extension_toolsCall) error {
    // handle tool call
    return nil
}

func (s *Extension_Server) Shutdown(ctx context.Context, call Extension_shutdown) error {
    // handle shutdown
    return nil
}
```

Error codes use Capnp built-in exception codes:

| Condition | Capnp Exception | Ordinal |
|-----------|----------------|---------|
| Parse error | `rpc.Exception_Type_Disconnected` | 1 |
| Method not implemented | Runtime panic in unimplemented method | — |
| Internal error | `rpc.Exception_Type_Application` | 5 |
| Tool not found | Return `ToolResult{isError:true}` with error text | — |
| Tool execution failure | Return `ToolResult{isError:true}` with error text | — |
| Init failed | Return error from `Initialize` method | — |

This approach eliminates error-code enums — errors are either Capnp-level exceptions (protocol failures) or structured results passed through the schema types.

### 7.4 Schema-Defined Types (No Manual Envelope)

Capnp's RPC layer handles message framing, correlation, and error propagation automatically. There is no manual envelope — the generated Go code from `protocol.capnp` provides:

- **Type-safe method dispatch** — `Extension_Server` implements interface methods by ordinal
- **Capability references** — The `Agent` and `Extension` interfaces are first-class capabilities passed during bootstrap
- **Automatic correlation** — Capnp RPC matches requests to responses internally via `rpc.Conn`
- **Error propagation** — Returned errors from server methods become Capnp exceptions on the caller side

Key generated types (from `capnpgen`):

```go
// Extension is a client to a remote Extension.
type Extension struct { capnp.Client }

func (c Extension) Initialize(ctx context.Context, params func(Extension_initialize_Params) error) (Extension_initialize_Results, error)
func (c Extension) ToolsCall(ctx context.Context, params func(Extension_toolsCall_Params) error) (Extension_toolsCall_Results, error)
func (c Extension) Shutdown(ctx context.Context, params func(Extension_shutdown_Params) error) error
func (c Extension) ServerInfo(ctx context.Context, params func(Extension_serverInfo_Params) error) (Extension_serverInfo_Results, error)

// Extension_Server is a server implementation.
type Extension_Server interface {
    Initialize(Extension_initialize) error
    ToolsCall(Extension_toolsCall) error
    Shutdown(Extension_shutdown) error
    ServerInfo(Extension_serverInfo) error
}
```

This replaces the hand-written `Envelope` struct, `sync.Map` correlation map, and string-based method dispatch with compile-time guaranteed types.

### 7.5 Extension Types

```go
type ExtensionType string
const (
    ExtTypeTool    ExtensionType = "tool"
    ExtTypeHook    ExtensionType = "hook"
    ExtTypeCommand ExtensionType = "command"
    ExtTypeRender  ExtensionType = "render"
    ExtTypeSandbox ExtensionType = "sandbox"
)

type ExtensionCapabilities struct {
    Tools           []ToolRegistration    `json:"tools,omitempty"`
    Hooks           []string              `json:"hooks,omitempty"`
    Commands        []string              `json:"commands,omitempty"`
    RenderTopics    []string              `json:"render_topics,omitempty"`
    SandboxProfiles []string              `json:"sandbox_profiles,omitempty"`
}

type ManagedExtension struct {
    Name   string
    Type   ExtensionType
    Source string
    Binary string
    Cmd    *exec.Cmd
    Client *Client
    Caps   ExtensionCapabilities
    alive  atomic.Bool
    // internal channels and context
}
```

### 7.6 ExtensionManager

```go
func NewExtensionManager(registry ToolRegistry,
    cfg ExtensionConfig, opts ...ExtensionOption) (*ExtensionManager, error)

func (m *ExtensionManager) Load(name string) error
func (m *ExtensionManager) Start(ctx context.Context, name string) error
func (m *ExtensionManager) StartAll(ctx context.Context) error
func (m *ExtensionManager) Stop(ctx context.Context, name string) error
func (m *ExtensionManager) Reload(ctx context.Context, name string) error
func (m *ExtensionManager) Shutdown(ctx context.Context) error
func (m *ExtensionManager) List() []ManagedExtension
```

### 7.7 Extension Lifecycle (Start Method)

```
1. exec.Command(ext.Binary) → start subprocess
2. Wire stdin/stdout/stderr pipes
3. Launch 4 goroutines:
   a. stdin writer:  reads ext.inputCh, writes Capnp frames to stdin pipe
   b. stdout reader: reads Capnp frames from stdout pipe, dispatches to capability handler
   c. health monitor: reads stderr pipe, sets ext.alive=false on EOF
   d. hot-reload watcher: fsnotify events → m.Reload(name)
4. Bootstrap: create rpc.Conn(pipe) on both sides
5. Resolve: agent calls ext.Initialize(ctx, params) → receives Capabilities
6. Register capabilities: for each tool → ToolRegistry.Register()
7. Close ext.readyCh → signal to agent event loop
```

### 7.8 SDK Types (xor-extension/sdk/)

```go
package sdk

func Serve(ext *Extension)   // blocks on Capnp RPC connection

type Extension struct {
    Name         string
    Version      string
    Tools        []Tool
    Hooks        []Hook
    Commands     []Command
    Render       RenderHandler
    OnInitialize func(ctx context.Context, config map[string]any) error
}

type Tool struct {
    Name        string
    Description string
    Schema      map[string]any
    Execute     func(ctx Context, args map[string]any) (*Result, error)
}

type Context struct {
    Exec     func(ctx context.Context, command string, opts ...ExecOption) (string, error)
    ReadFile func(path string) (string, error)
    WriteFile func(path string, content string) error
    Fetch    func(url string, opts ...FetchOption) (*HTTPResponse, error)
    Getenv   func(key string) string
    Log      func(format string, args ...any)
    Progress func(percent int, message string)
    Config   func() map[string]any
}

type Result struct {
    Content []ContentPart
    IsError bool
}

func TextResult(text string) *Result
func JSONResult(data any) *Result
func ErrorResult(err error) *Result
func MultiResult(parts ...ContentPart) *Result
```

### 7.9 3-Tier Discovery

| Scope | Path | Priority |
|-------|------|----------|
| Project-local | `<project>/.xor/extensions/<name>/` | Highest |
| User-wide | `~/.xor/extensions/<name>/` | Medium |
| Ship-embedded | `//go:embed` (compiled binary) | Lowest |

Algorithm: Walk tiers in order, first match per name wins.

### 7.10 Crash Isolation (4 Levels)

| Level | Mechanism | Effect |
|-------|-----------|--------|
| Subprocess isolation | Separate OS process | Crash kills only the extension, agent sees pipe close |
| Context cancellation | `context.WithCancel()` per extension | All 4 goroutines exit cleanly |
| `alive` atomic | Health monitor detects stderr close | `alive.Store(false)` — agent stops routing to this ext |
| Tool wrapper | `makeExtensionToolExecutor()` catches errors | Returns `ToolResult{isError:true}` to LLM |

### 7.11 Example Extension

```go
// ~/.xor/extensions/code-review/main.go
package main

import "github.com/earendil-works/xor/xor-extension/sdk"

func main() {
    sdk.Serve(&sdk.Extension{
        Name:    "code-review",
        Version: "1.0.0",
        Tools: []sdk.Tool{{
            Name:        "code-review",
            Description: "Run Go static analysis",
            Schema:      map[string]any{...},
            Execute: func(ctx sdk.Context, args map[string]any) (*sdk.Result, error) {
                path, _ := args["path"].(string)
                ctx.Log("reviewing %s", path)
                out, _ := ctx.Exec(ctx.RequestContext(), "go vet "+path)
                return sdk.TextResult(out), nil
            },
        }},
    })
}
```

### 7.12 Milestones (~13 days total)

| # | Deliverable | Effort |
|---|-------------|--------|
| 1 | `types.go` — types + constants | 0.5 day |
| 2 | `capnp/protocol.capnp` — Capn Proto schema (Extension + Agent interfaces) | 1 day |
| 3 | `client.go` — Client with Capnp rpc.Conn + capability dispatch | 1 day |
| 4 | `goroutines.go` — 4 lifecycle goroutines + GoRecovered | 1 day |
| 5 | `discovery.go` — 3-tier search, compile, infer type | 1 day |
| 6 | `manager.go` — ExtensionManager + StartAll/Shutdown/Reload | 2 days |
| 7 | `watcher.go` — fsnotify hot reload | 0.5 day |
| 8 | `build.go` — compile function, CompileError | 0.5 day |
| 9 | `ship.go` + `embed.go` — ship embedding + code generation | 1 day |
| 10 | `xor-extension/sdk/` — SDK (serve, extension, context, result) | 2 days |
| 11 | ToolRegistry integration (Register/Unregister wiring) | 0.5 day |
| 12 | Tests + integration test with subprocess | 2 days |

---

## 8. Directory Layout & Config Precedence

### 8.1 Global (`~/.xor/`)

```
~/.xor/
├── config.yaml              # Global user config
├── profiles/
│   ├── default.yaml         # Built-in default
│   ├── secure-coding.yaml
│   ├── data-science.yaml
│   └── minimal.yaml
├── extensions/
│   ├── code-review/         # Extension source tree
│   │   ├── main.go
│   │   ├── go.mod
│   │   └── go.sum
│   └── vuln-scan/
│       ├── main.go
│       └── go.mod
├── cache/
│   ├── extensions/          # Compiled extension binaries
│   │   ├── code-review@v1.0.0
│   │   └── vuln-scan@v1.2.0
│   └── oci/                 # OCI image cache (sandbox rootfs)
├── sessions/
│   ├── sessions.db            # Turso primary store (libsql, MVCC)
│   └── <encoded-cwd-path>/    # JSONL export directory
│       ├── <session-id>.jsonl
│       └── <session-id>.jsonl
├── skills/
│   ├── SKILL.md
│   └── code-analysis/
│       └── SKILL.md
└── themes/
    ├── default.json
    ├── dark-monokai.json
    └── nord.json
```

### 8.2 Project-Local (`.xor/`)

```
.xor/
├── config.yaml               # Project-local config
├── profiles/
│   └── team-ci.yaml          # Team-shared profiles
├── extensions/
│   └── internal-tool/        # Project-specific extensions
│       ├── main.go
│       └── go.mod
├── skills/
│   └── project-conventions/
│       └── SKILL.md
└── themes/
    └── brand.json            # Project-specific theme
```

### 8.3 Config Resolution: 4-Layer Merge

```
Layer 1: Built-in defaults   → compiled into xor binary (lowest priority)
Layer 2: Global config       → ~/.xor/config.yaml
Layer 3: Project config      → .xor/config.yaml (walk up to .git root)
Layer 4: CLI flags           → -p, --model, --thinking, etc. (highest priority)
```

**Merge rules:**
- Scalars → highest wins
- Lists → replace (no auto-merge)
- Maps → deep-merge
- `null` → explicitly unset

**Project config discovery:** Walk up from CWD, check `.xor/config.yaml` per directory, stop at `.git` boundary or filesystem root.

### 8.4 Precedence Summary

| Setting | Layer 1 (Built-In) | Layer 2 (~/.xor/) | Layer 3 (.xor/) | Layer 4 (CLI) |
|---------|-------------------|--------------------|-----------------|---------------|
| Config YAML | embedded | `~/.xor/config.yaml` | `.xor/config.yaml` | `--provider`, `--model` |
| Profiles | `embedded/*.yaml` | `~/.xor/profiles/` | `.xor/profiles/` | `--profile <name>` |
| Extensions | ship-embedded | `~/.xor/extensions/` | `.xor/extensions/` | `--extension <path>` |
| Skills | ship-embedded | `~/.xor/skills/` + `~/.agents/skills/` | `.xor/skills/` + `.agents/skills/` | `--skill <path>` |
| Themes | `embedded/*.json` | `~/.xor/themes/` | `.xor/themes/` | `--theme <name>` |
| Sessions | — | `~/.xor/sessions/` (Turso DB + JSONL export) | `.xor/sessions.db` | `--session <id>` |
| Extension cache | — | `~/.xor/cache/extensions/` | — | — |
| OCI cache | — | `~/.xor/cache/oci/` | — | — |

### 8.5 Profile Discovery Order

```
1. Built-in profiles   → compiled via //go:embed
2. Global profiles     → ~/.xor/profiles/*.yaml
3. Project profiles    → .xor/profiles/*.yaml
4. CLI --profile flag  → selected from any layer
5. Composite profile   → --profile a,b,c (left-to-right deep-merge)
```

### 8.6 Profile Resolution Algorithm

```go
func resolveProfile(name string) (*Profile, error) {
    if p := findEmbedded(name); p != nil { return p, nil }
    if p := findProjectProfile(name); p != nil { return resolveExtends(p) }
    if p := findGlobalProfile(name); p != nil { return resolveExtends(p) }
    return nil, fmt.Errorf("profile %q not found", name)
}

func resolveExtends(p *Profile) (*Profile, error) {
    if p.Extends == "" { return p, nil }
    parent, err := resolveProfile(p.Extends)
    if err != nil { return nil, err }
    return deepMerge(parent, p), nil
}
```

### 8.7 Composite Profiles

```bash
xor --profile default,secure-coding,team-ci
```

Each profile's extends chain is resolved individually before the composite merge. The three flattened profiles are deep-merged left-to-right.

### 8.8 Extension Lockfile

```yaml
# .xor/extensions.lock
code-review:
  version: "1.0.0"
  sha256: "abc123..."
  resolved: "2026-06-04T10:00:00Z"
vuln-scan:
  version: "1.2.0"
  sha256: "def456..."
  resolved: "2026-06-03T15:30:00Z"
```

Recorded during `xor ship`; used for cache invalidation and audit trail.

---

## 9. Ship Pipeline

### 9.1 Pipeline Diagram

```
┌─────────────────────────────────────────────────────────────────────────┐
│                      xor ship --profile <name>                           │
├─────────────────────────────────────────────────────────────────────────┤
│                                                                          │
│  Step 1: Parse CLI                                                      │
│   ├── --profile, --target, --output, --compress, --no-sandbox           │
│   └── Validate: profile exists, targets valid                           │
│                                                                          │
│  Step 2: Resolve Profile                                                │
│   ├── resolveProfile(name) → follows extends chain → deep-merge         │
│   ├── Read extensions list from profile                                 │
│   ├── Read sandbox config from profile                                  │
│   └── Output: flattened *Profile (extends already resolved)             │
│                                                                          │
│  Step 3: Compile Extensions                                             │
│   ├── For each extension in profile.extensions:                         │
│   │   ├── Discover source (project → user → built-in)                   │
│   │   ├── go build -o <cache>/<name>@<hash>                             │
│   │   ├── GOOS/GOARCH = target (cross-compile, CGO_ENABLED=0)           │
│   │   ├── Hash source tree for cache                                    │
│   │   └── Optionally UPX-compress before embedding                      │
│   └── Output: list of compiled extension binary paths                   │
│                                                                          │
│  Step 4: Resolve Sandbox Assets                                         │
│   ├── If sandbox.mode == "gvisor":                                      │
│   │   ├── Embed runsc binary per target (linux/amd64, linux/arm64)      │
│   │   └── Download/already-cached OCI rootfs                            │
│   └── If --no-sandbox: skip runsc, skip rootfs                          │
│                                                                          │
│  Step 5: Pull OCI Images (optional)                                     │
│   ├── For each --cache-image flag: crane.Pull(image)                    │
│   ├── Flatten to tar.gz                                                  │
│   └── Cache in ~/.xor/cache/oci/                                        │
│                                                                          │
│  Step 6: Generate Go Source Tree                                        │
│   ├── Create temp dir: ~/.xor/ship/<name>-<timestamp>/                  │
│   ├── go mod init github.com/ship/<name>                                │
│   ├── Generate main.go with //go:embed directives                       │
│   ├── Generate embed_profiles.go (profile YAML)                         │
│   ├── Generate embed_extensions.go (extension binaries)                 │
│   ├── Generate embed_sandbox.go (runsc + rootfs)                        │
│   └── Copy xor dependency (go.mod replace directive)                    │
│                                                                          │
│  Step 7: Compile Binary                                                 │
│   ├── GOOS=<target> GOARCH=<arch> go build -o <output>/<name>           │
│   ├── -ldflags="-s -w" (strip debug info)                               │
│   └── -trimpath (remove build paths)                                    │
│                                                                          │
│  Step 8: (Optional) UPX Compression                                     │
│   ├── upx --best --lzma <output>/<name>                                 │
│   └── ~40-60% size reduction                                            │
│                                                                          │
│  Step 9: Cleanup                                                        │
│   ├── Remove temp generation directory                                  │
│   ├── Print success: binary size, targets, embedded assets              │
│   └── Output summary                                                     │
│                                                                          │
└─────────────────────────────────────────────────────────────────────────┘
```

### 9.2 Flags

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
--extension     []string  Additional extensions to include
--verbose       bool      Verbose build output (default: false)
--version       string    Version string to embed (default: dev)
```

### 9.3 Output Structure

```
./dist/
├── my-agent-linux-amd64          # ~45 MB (with runsc + rootfs)
├── my-agent-linux-arm64          # ~45 MB
├── my-agent-darwin-amd64         # ~15 MB (no runsc)
└── my-agent-windows-amd64.exe    # ~15 MB (no runsc)
```

### 9.4 Binary Size Budget

| Component | Size | Notes |
|-----------|------|-------|
| Go runtime + xor agent | ~15 MB | Compiled, stripped (-s -w) |
| Profile YAML | ~1 KB | Negligible |
| Per extension binary | ~5-10 MB | Go subprocess binary |
| runsc | ~30 MB | gVisor OCI runtime |
| OCI rootfs (alpine) | ~5 MB | Squashed tar.gz |
| Extra cached images | varies | Per --cache-image |

**Target sizes:** 15 MB (minimal) → 55-65 MB (sandbox + 2 extensions) → 20-30 MB (UPX).

### 9.5 Extension Embedding Strategy

At ship time:
1. Extensions compiled as standalone Go binaries per target (`CGO_ENABLED=0`)
2. Compiled binaries stored in `extensions/` under generation tree
3. `embed_extensions.go` contains `//go:embed extensions/*`
4. At runtime, embedded binaries are extracted to cache directory
5. Spawned as subprocesses — identical lifecycle to dev mode

Generated embed file:
```go
//go:embed extensions/*
var extensionsFS embed.FS

func embeddedExtensions() map[string][]byte {
    m := make(map[string][]byte)
    entries, _ := extensionsFS.ReadDir("extensions")
    for _, e := range entries {
        data, _ := extensionsFS.ReadFile("extensions/" + e.Name())
        m[e.Name()] = data
    }
    return m
}
```

### 9.6 Profile Baking

Before embedding, the profile is **flattened** — all extends chains resolved, resulting in a single YAML document. The embedded profile becomes the default for the shipped binary. The shipped binary still accepts `--profile` at runtime to override.

Generated `main.go`:
```go
//go:embed profile.yaml
var profileYAML string

//go:embed extensions/*
var extensionsFS embed.FS

func main() {
    opts := []xorcli.Option{
        xorcli.WithEmbeddedProfile(profileYAML),
        xorcli.WithEmbeddedExtensions(extensionsFS),
    }
    xorcli.Run(ctx, opts...)
}
```

### 9.7 Self-Test (`--self-test` flag)

Shipped binaries include a `--self-test` flag that:
1. Extracts embedded extensions
2. Verifies each responds to initialize
3. Verifies runsc (if sandbox mode)
4. Runs short provider connectivity test
5. Exits cleanly with pass/fail

### 9.8 Use Cases

```bash
# 1. Minimal (no sandbox, no extensions)
xor ship --profile minimal --no-sandbox --output ./dist/micro-agent
# → ~15 MB

# 2. Secure coding agent (Linux only, UPX compressed)
xor ship --profile secure-coding --target linux/amd64 --compress
# → ~35 MB compressed

# 3. Data science agent with cached images
xor ship --profile data-science \
    --cache-image python:3.12 \
    --output ./dist/ds-agent
# → ~150 MB

# 4. Multi-arch distribution
xor ship --profile default \
    --target linux/amd64,linux/arm64,darwin/amd64,darwin/arm64 \
    --output ./dist/release/
# → 4 binaries
```

---

## 10. Key Open Questions & Decisions

### 10.1 Decisions Made

| Decision | Rationale |
|----------|-----------|
| **4 workspace modules** (xor-llm, xor-agent, xor-extension, xor-cli) | Clear separation of concerns; xor-extension is a zero-dep SDK |
| **Functional options** over monolithic config struct | Testable, composable, each option validates independently |
| **Operations interfaces** (ReadOps, WriteOps, etc.) over global fs calls | Testable with mocks, decouples tools from real filesystem |
| **Compile-time provider switch** over runtime registry | No dynamic dispatch overhead, simpler wiring |
| **`atomic.Int32` for AgentState** over `sync.Mutex` | Lock-free reads from TUI footer goroutine |
| **Event-driven agent loop** (select on 5 channels) over procedural loop | Cleaner concurrency, easier to add new event sources |
| **Extension subprocess protocol** (Capnp RPC) over JSONL/Go plugin | Subprocess crash isolation, cross-compilation, no cgo; Capnp provides schema-typed interfaces, capability model for bi-directional calls, and zero-copy message framing |
| **`xor-extension` as separate module** with zero deps | Extension binaries stay small, no dependency conflicts |
| **Bubble Tea** over tview/tcell | Charm ecosystem familiarity, simpler component model |
| **glamour** for markdown over custom renderer | Established, handles edge cases (tables, code blocks) |
| **Bounded semaphore tool pool** over unbounded goroutines | Predictable resource usage under heavy tool use |
| **Per-file mutation queue** over global lock | Parallel tool execution without same-file races |
| **4-layer config** (built-in → global → project → CLI) | Standard precedence pattern; project-local overrides |
| **Profile extends chain + composite profiles** | Composition over monolithic config; team sharing |
| **Start with `flag.FlagSet`, Cobra in Phase 9** | Cobra's value only justified when `xor ship` has 9+ flags |
| **Session storage: Turso embedded database** (primary) + JSONL (export/backup) | Turso (turso.tech/database/tursogo) provides MVCC concurrent writes, fast SQL queries, and optional cloud sync via Push()/Pull(). JSONL is retained as an export format for human readability and migration. The SessionStore interface is abstracted behind database/sql so the store backend is swappable. |
| **User-facing config: YAML** | Human-readable, standard tool format |
| **Skills from `~/.agents/skills/` and `.agents/skills/`** | Pi-compatible skill directory layout |

### 10.2 Open Questions (Need Prototyping)

| Question | Context | What to Prototype |
|----------|---------|-------------------|
| **Streaming token throughput** in TUI | Can Bubble Tea render ~100 tokens/second without jank? | Prototype: glamour rendering in bubble/viewport with streaming input |
| **glamour table rendering** at narrow widths | Code blocks and tables may break at <80 cols | Prototype: viewport resizing with long markdown lines |
| **Extension compile latency** | `go build` on first start adds 500ms-3s per extension | Prototype: cache + background precompile in dev mode |
| **runsc binary size** on non-Linux | ~30 MB bundled; does UPX work on Go+runsc? | Prototype: cross-compile runsc, measure UPX ratio |
| **Session Turso write performance** | Turso's MVCC engine handles concurrent writes efficiently, but token-level inserts may benefit from batching | Prototype: batch insert every N tokens with periodic flush; compare against JSONL write throughput |
| **Multi-profile extends depth** | Deep extends chains (5+) may be slow to resolve | Prototype: resolveProfile() with cycle detection |
| **fsnotify on network filesystems** | NFS/FUSE may not trigger reliably | Fallback: periodic poll every 3s |
| **OCI image pull during ship** | `crane.Pull` adds 5-30s per image; should it be async? | Prototype: parallel pulls + progress reporting |
| **TUI overlay stacking** | Multiple overlays (help + session picker) need Z-ordering | Prototype: OverlayManager with stacking and backdrop dimming |

### 10.3 Risks

| Risk | Likelihood | Impact | Mitigation |
|------|-----------|--------|------------|
| TUI performance with streaming markdown | Medium | High — unusable at low refresh | Early prototype (milestone 7.3), benchmark with glamour |
| Extension compile latency frustrates dev loop | High | Medium — slow iteration | Cache based on source hash; precompile in background goroutine |
| `go.work` import path complexity | Low | Medium — module resolution bugs | Start with single module, split after core agent works |
| Cross-compilation of extensions (non-Go) | Medium | Medium — ship pipeline breaks | Document GOOS/GOARCH requirements; CGO_ENABLED=0 enforced |
| Session store corruption during crash | Medium | High — lost conversation | Atomic writes (write to temp → rename); periodic flush every N entries |
| runsc distribution rights | Low | High — legal issue | gVisor is Apache 2.0; check compatibility before embedding |

### 10.4 Testing Priorities

| Test Type | Priority | When |
|-----------|----------|------|
| xor-llm unit tests | P0 | Phase 1 |
| Agent loop with MockProvider | P0 | Phase 2 |
| Tool system with MockOps | P0 | Phase 3 |
| Config loading + 4-layer merge | P0 | Phase 4 |
| Session persistence + tree | P0 | Phase 5 |
| Extension capnp bootstrap/capability handshake | P1 | Phase 5 |
| TUI model unit tests | P1 | Phase 7 |
| TUI↔Agent bridge concurrency (race detector) | P1 | Phase 7 |
| Profile merge + extends chain | P1 | Phase 6 |
| Ship pipeline orchestration | P2 | Phase 8 |
| E2E with real API calls | P2 | Phase 10 |

---

> **This plan supersedes all earlier partial plans (Pass 1, Pass 2, Pass 3).**
>
> File inventory: ~140 Go source files across 4 workspace modules plus test utilities.
> Timeline: 10-11 weeks to full implementation.
> Dependencies: 11 Go libraries, all pure Go, zero cgo.
