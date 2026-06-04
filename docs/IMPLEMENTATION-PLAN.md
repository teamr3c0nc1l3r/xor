# Xor: Merged Implementation Plan (Pass 3)

> **Based on:** Pass 2 merged plan + DI Review + Goroutine Review + Library Choices Review + TUI Design Review + Extension System Design + Packaging/Ship Review
>
> **Pass 3 incorporates:**
> - **TUI Design** — xor-tui-design.md (18 files, 6 subdirectories, component hierarchy, 3 event flow patterns, 30 Msg types, 22 Pi features mapped to Bubble Tea)
> - **Extension System** — extension-system-design.md (12 files, JSON-RPC subprocess protocol, separate SDK module, 4 lifecycle goroutines, 13-day milestone table)
> - **Packaging & Ship** — PASS3-PACKAGING-SHIP.md (4-layer config, profile inheritance, 9-step ship pipeline, cross-compilation, recommendations)
>
> **Date:** 2026-06-04 | **Status:** Planning — updated for Pass 3 integration

---

## Table of Contents

1. [Go Workspace & Module Structure](#1-go-workspace--module-structure)
2. [Implementation Order & Dependencies](#2-implementation-order--dependencies)
3. [Package-by-Package Layout **⟵ UPDATED Pass 3**](#3-package-by-package-layout)
4. [Key Interfaces & Types **⟵ UPDATED Pass 3**](#4-key-interfaces--types)
5. [Suggested Go Libraries **⟵ UPDATED Pass 3**](#5-suggested-go-libraries)
6. [Dependency Injection Pattern **⟵ UPDATED Pass 3**](#6-dependency-injection-pattern)
7. [Concurrency Model **⟵ UPDATED Pass 3**](#7-concurrency-model)
8. [Error Handling Patterns](#8-error-handling-patterns)
9. [Extension System Implementation **⟵ REPLACED Pass 3**](#9-extension-system-implementation)
10. [TUI Design **⟵ NEW Pass 3**](#10-tui-design)
11. [Ship / Build Pipeline **⟵ REPLACED Pass 3**](#11-ship--build-pipeline)
12. [Directory Layout & Config Precedence **⟵ NEW Pass 3**](#12-directory-layout--config-precedence)
13. [Profile System **⟵ NEW Pass 3**](#13-profile-system)
14. [Testing Strategy **⟵ UPDATED Pass 3**](#14-testing-strategy)
15. [Development Milestones **⟵ UPDATED Pass 3**](#15-development-milestones)
16. [Review Cross-Reference: What Changed **⟵ REPLACED Pass 3**](#16-review-cross-reference-what-changed)

---

## 1. Go Workspace & Module Structure

### Directory Layout

```
xor/
├── go.work                      # Go workspace
│
├── xor-llm/                     # Core LLM library — zero deps beyond stdlib
│   ├── go.mod                   # module github.com/earendil-works/xor/xor-llm
│   ├── types.go                 # ContentBlock, Message, Request, Response, Role, Usage
│   ├── provider.go              # Provider interface, ProviderRegistry (interface)
│   ├── thinking.go              # ThinkingConfig, ThinkingLevel, level maps
│   ├── model.go                 # Model struct, Cost struct
│   ├── model_registry.go        # ModelRegistry (interface), bundled models
│   ├── token/
│   │   └── counter.go           # Token counting (optional; provider API is source of truth)
│   ├── util/
│   │   └── uuid.go              # crypto/rand UUID v4 (no external dep)
│   ├── anthropic/
│   │   ├── provider.go          # Anthropic provider (messages API)
│   │   ├── converter.go         # Xor types ↔ Anthropic API types
│   │   └── thinking.go          # Thinking level → Anthropic budget mapping
│   ├── openai/
│   │   ├── provider.go          # OpenAI provider (responses API)
│   │   └── converter.go
│   └── google/
│       ├── provider.go          # Google Gemini provider
│       └── converter.go
│
├── xor-agent/                   # Agent framework — depends on xor-llm
│   ├── go.mod                   # module github.com/earendil-works/xor/xor-agent
│   ├── agent.go                 # Agent struct, NewAgent(), Shutdown(), event loop
│   ├── agent_option.go          # AgentOption type + WithXxx() constructors
│   ├── lifecycle.go             # Lifecycle interface, LifecycleGroup
│   ├── system_prompt.go         # SystemPrompt builder
│   ├── config.go                # AgentConfig, ToolSetConfig
│   ├── session/
│   │   ├── session.go           # Session struct, SessionID type
│   │   ├── store.go             # SessionStore interface (JSONL)
│   │   ├── store_jsonl.go       # JSONL implementation
│   │   ├── entry.go             # Entry types
│   │   └── tree.go              # Tree navigation (id/parentId traversal)
│   ├── compaction.go            # Compaction (trigger, summarize, replace)
│   ├── compaction_watcher.go    # Background compaction goroutine
│   ├── tools/
│   │   ├── tool.go              # ToolDefinition, AgentTool, ToolResult, ToolExecuteFn
│   │   ├── registry.go          # ToolRegistry (interface) with Register/Unregister/Get/List
│   │   ├── toolset.go           # RegisterAllTools(registry, ToolSetConfig)
│   │   ├── read.go              # NewReadTool(ops ReadOperations)
│   │   ├── write.go             # NewWriteTool(ops WriteOperations)
│   │   ├── edit.go              # NewEditTool(ops EditOperations) + diff engine
│   │   ├── bash.go              # NewBashTool(ops BashOperations)
│   │   ├── grep.go              # NewGrepTool(ops GrepOperations)
│   │   ├── find.go              # NewFindTool(ops FindOperations)
│   │   ├── ls.go                # NewLsTool(ops LsOperations)
│   │   ├── operations.go        # Operations interfaces (ReadOps, WriteOps, BashOps, etc.)
│   │   ├── truncation.go        # Truncation engine
│   │   ├── mutation_queue.go    # Per-file serialization + bounded semaphore pool
│   │   ├── worker_pool.go       # Bounded goroutine pool for tool execution
│   │   ├── diff.go              # Edit diff engine
│   │   └── path.go              # Path utilities (ExpandPath, ResolveToCwd, PathExists)
│   ├── hooks.go                 # Hook types, HookRegistry (interface)
│   ├── extension/               # **⟵ FULLY UPDATED: 12 files**
│   │   ├── types.go             # ExtensionType, ManagedExtension, ExtensionCapabilities
│   │   ├── manager.go           # ExtensionManager — lifecycle, StartAll, Shutdown, Reload
│   │   ├── client.go            # JSONL Client — request correlation via sync.Map pending map
│   │   ├── protocol.go          # Envelope types, method constants, error codes, params/results
│   │   ├── discovery.go         # 3-tier discovery (project → user → ship-embedded)
│   │   ├── build.go             # compile(), CompileError, cache management
│   │   ├── ship.go              # Ship mode embedding, ShipPlan, code generation
│   │   ├── goroutines.go        # writeStdinLoop, readStdoutLoop, healthMonitor, GoRecovered
│   │   ├── watcher.go           # fsnotify-based hot reload per extension
│   │   └── embed.go             # Embedded extension extraction at runtime
│   ├── skills/
│   │   ├── skill.go             # Skill struct
│   │   └── loader.go            # SkillLoader (discovery, injection)
│   └── sandbox/
│       ├── provider.go          # SandboxProvider interface
│       ├── local.go             # LocalProvider (direct os/exec)
│       └── router.go            # Tool routing (sandboxed vs direct)
│
├── xor-extension/               # **⟵ NEW Pass 3: Separate SDK module for extensions**
│   ├── go.mod                   # module github.com/earendil-works/xor/xor-extension
│   ├── sdk/
│   │   ├── serve.go             # Serve() entry point — JSONL protocol handler
│   │   ├── extension.go         # Extension struct, Tool struct, Hook struct, Command struct
│   │   ├── context.go           # Context type (ctx.Exec, ctx.ReadFile, ctx.Fetch, ctx.Log, ctx.Progress)
│   │   ├── protocol.go          # SDK-side JSONL protocol handling
│   │   └── result.go            # Result, TextResult, ErrorResult, MultiResult builders
│   └── go.sum
│
├── xor-cli/                     # CLI layer — depends on xor-agent
│   ├── go.mod                   # module github.com/earendil-works/xor/xor-cli
│   ├── main.go                  # Entry point (signal-aware, LifecycleGroup)
│   ├── options.go               # xorcli.Option type + WithEmbeddedProfile/Extensions/Runsc/Rootfs  **⟵ NEW**
│   ├── self_test.go             # --self-test flag for shipped binaries                **⟵ NEW**
│   ├── config.go                # Config loading (defaults → global → project → CLI)
│   ├── config/
│   │   └── options_builder.go   # Config → constructor options mapping
│   ├── flags.go                 # CLIFlags struct + ParseFlags()
│   ├── build_plan.go            # BuildPlan struct, PlanFromConfig()
│   ├── modes/
│   │   ├── interactive.go       # Interactive mode entry (starts TUI)
│   │   ├── print.go             # Print mode (prompt → response → exit)
│   │   ├── json.go              # JSON mode (events as JSON lines)
│   │   └── rpc.go               # RPC mode (JSONL stdin/stdout protocol)
│   ├── tui/                     # **⟵ FULLY UPDATED: 18 files, 6 subdirectories**
│   │   ├── app.go               # Top-level Model, Init(), Update(), View()
│   │   ├── app_init.go          # tea.Program creation, config wiring, startup
│   │   ├── model.go             # AppModel struct — root model definition
│   │   ├── msg.go               # All 30 Msg type definitions
│   │   ├── constants.go         # Key constants (max lines, buffer sizes, timing)
│   │   ├── agent_cmd.go         # tea.Cmd wrappers: AgentCmd, StreamWatcher, CancelAgent
│   │   ├── agent_bridge.go      # AgentOutputCh reader goroutine → program.Send()
│   │   ├── editor/              # Input: textarea + completion
│   │   │   ├── editor.go        # EditorModel, Init/Update/View, textarea
│   │   │   ├── autocomplete.go  # @-fuzzy finder + /-slash command completion
│   │   │   ├── history.go       # ↑/↓ input history ring buffer
│   │   │   ├── shell.go         # !/!! shell command execution
│   │   │   └── image_paste.go   # Ctrl+V image paste (nice-to-have)
│   │   ├── view/                # Layout: messages, footer, thinking
│   │   │   ├── main_view.go     # Overall layout composition
│   │   │   ├── messages.go      # MessageList component (markdown + code)
│   │   │   ├── footer.go        # FooterBar (git, model, tokens, cost, thinking)
│   │   │   ├── thinking.go      # ThinkingIndicator (spinner + level border)
│   │   │   └── sidebar.go       # File tree sidebar (overlay/popup)
│   │   ├── messages/            # Rendering: markdown, tool boxes, diffs
│   │   │   ├── message_list.go  # MessageListModel — scrollable list
│   │   │   ├── markdown.go      # glamour markdown rendering wrapper
│   │   │   ├── tool_box.go      # ToolBox (collapsible, color-coded)
│   │   │   ├── diff_box.go      # DiffHighlight (green/red/gray)
│   │   │   └── image_rend.go    # Kitty/iTerm2 image protocol (nice-to-have)
│   │   ├── commands/            # Slash commands, model/thinking cycling
│   │   │   ├── slash_cmd.go     # SlashCommand discovery + dispatch
│   │   │   ├── model_picker.go  # Ctrl+P model cycling
│   │   │   └── thinking_picker.go # Shift+Tab thinking level cycling
│   │   ├── overlay/             # Session picker, tree nav, help
│   │   │   ├── session_picker.go # /resume session picker overlay
│   │   │   ├── tree_view.go     # /tree navigation overlay
│   │   │   └── help_view.go     # Keybinding help overlay
│   │   └── theme.go             # 51→15 token style mapping → lipgloss styles
│   ├── theme.go                 # Theme loading + ANSI rendering
│   ├── profiles/
│   │   ├── profile.go           # Profile struct, deep-merge logic, extends resolution
│   │   ├── loader.go            # Profile discovery (builtin → global → project)
│   │   ├── lock.go              # Extension lockfile management (extensions.lock) **⟵ NEW**
│   │   └── ship.go              # Ship pipeline (code gen + embed + compile, 9 steps)
│   ├── retry.go                 # Auto-retry logic (exponential backoff)
│   └── message_queue.go         # Steering + follow-up message queuing
│
├── xortest/                     # Shared test utilities (distributed as internal)
│   ├── mock_provider.go         # MockProvider for agent tests
│   └── mock_ops.go              # MockReadOps, MockWriteOps, etc.
│
├── docs/
│   ├── ARCHITECTURE.md
│   ├── IMPLEMENTATION-PLAN.md   # ← This file (Pass 3)
│   └── extension-system-design.md  # Standalone extension design doc
│
├── .llm-wiki/
└── CHANGELOG.md
```

### Module Paths & Dependencies

| Module | Import Path | Depends On |
|--------|-------------|------------|
| `xor-llm` | `github.com/earendil-works/xor/xor-llm` | stdlib only |
| `xor-agent` | `github.com/earendil-works/xor/xor-agent` | `xor-llm` |
| `xor-extension` | `github.com/earendil-works/xor/xor-extension` | stdlib only (separate workspace module, **zero external deps**) |
| `xor-cli` | `github.com/earendil-works/xor/xor-cli` | `xor-agent` (+ transitive `xor-llm`) |
| `xortest` | `github.com/earendil-works/xor/xortest` | `xor-llm`, `xor-agent` |

### Notable Module Design Decisions

- **`xor-extension` is a fourth module** in the workspace, not a subpackage of `xor-agent`. Extensions write `import "github.com/earendil-works/xor/xor-extension/sdk"` without pulling in `xor-agent` or `xor-llm`. This keeps extension binaries small and avoids module dependency version conflicts.
- The SDK module has **zero external dependencies** — only Go standard library. This is critical for extension authors and for CI build times.

---

## 2. Implementation Order & Dependencies

### Dependency Graph

```
Phase 1 ──────────────────────────────────────────────
  xor-llm/types.go              ← no deps
  xor-llm/provider.go           ← depends on types
  xor-llm/thinking.go           ← depends on types
  xor-llm/model.go              ← depends on types
  xor-llm/model_registry.go     ← depends on model
  xor-llm/util/uuid.go          ← no deps

Phase 2 ──────────────────────────────────────────────
  xor-llm/anthropic/            ← depends on provider + types
  xor-llm/token/counter.go      ← depends on types (optional)

Phase 3 ──────────────────────────────────────────────
  xor-agent/lifecycle.go        ← no xor deps (interface + LifecycleGroup)
  xor-agent/agent_option.go     ← depends on types
  xor-agent/agent.go            ← depends on xor-llm (Provider, Request/Response)
  xor-agent/system_prompt.go    ← depends on types
  xor-agent/session/            ← depends on types
  xor-agent/compaction.go       ← depends on session
  xor-agent/compaction_watcher.go ← depends on compaction + agent

Phase 4 ──────────────────────────────────────────────
  xor-agent/tools/              ← depends on types
  xor-agent/tools/operations.go ← abstract I/O interfaces
  xor-agent/tools/truncation.go ← used by all tools
  xor-agent/tools/diff.go       ← used by edit tool
  xor-agent/tools/worker_pool.go ← bounded semaphore pool
  xor-agent/tools/mutation_queue.go ← concurrent safety
  xor-agent/tools/read.go, write.go, edit.go, bash.go, grep.go, find.go, ls.go
  xor-agent/tools/registry.go   ← ToolRegistry interface (Register/Unregister/Get/List)
  xor-agent/tools/toolset.go    ← RegisterAllTools()

Phase 5 ──────────────────────────────────────────────
  xor-agent/hooks.go            ← depends on types, HookRegistry
  xor-agent/skills/             ← depends on agent + types
  xor-agent/sandbox/            ← depends on tools + agent

  xor-agent/extension/          ← Pass 3 extension system (12 files, ~13 days)
  xor-extension/sdk/            ← Zero-dep SDK module

Phase 6 ──────────────────────────────────────────────
  xor-cli/flags.go              ← no xor deps
  xor-cli/config.go             ← depends on xor-agent Config
  xor-cli/config/options_builder.go ← depends on config + agent_option
  xor-cli/build_plan.go         ← depends on config
  xor-cli/main.go               ← depends on xor-agent
  xor-cli/modes/print.go        ← depends on xor-agent

Phase 7 ──────────────────────────────────────────────
  xor-cli/theme.go              ← depends on types
  xor-cli/profiles/             ← depends on config (profile, loader, lock, ship)
  xor-cli/tui/                  ← 18 files across 6 subdirectories
  xor-cli/tui/agent_cmd.go      ← tea.Cmd wrappers (bridge bubbletea ↔ agent)
  xor-cli/tui/agent_bridge.go   ← AgentOutputCh → program.Send() goroutine
  xor-cli/modes/interactive.go

Phase 8 ──────────────────────────────────────────────
  xor-cli/retry.go              ← depends on xor-llm provider errors
  xor-cli/message_queue.go      ← depends on agent
  xor-cli/modes/json.go         ← depends on agent
  xor-cli/modes/rpc.go          ← depends on agent
  xor-cli/options.go            ← xorcli.Option types for ship embedding
  xor-cli/self_test.go          ← --self-test flag

Phase 9 ──────────────────────────────────────────────
  xor-llm/openai/               ← depends on provider
  xor-llm/google/               ← depends on provider
  xor-cli/profiles/ship.go      ← 9-step ship pipeline (depends on profiles + agent + options)

Phase 10 ──────────────────────────────────────────────
  Integration: full E2E tests with real API calls
  Documentation: README, ARCHITECTURE.md, all doc comments
  CHANGELOG entries
```

### Critical Path

The **critical path** to a working `xor -p "hello"` command is:

```
types.go → provider.go → thinking.go → model.go → model_registry.go
  → lifecycle.go → agent_option.go → agent.go → system_prompt.go
  → session/ → compaction.go
  → tools/tool.go → tools/operations.go → tools/registry.go → tools/read.go, write.go, edit.go, bash.go
  → flags.go → config.go → config/options_builder.go → build_plan.go
  → modes/print.go → main.go
```

Estimated: **6-8 weeks** to first working print mode.

---

## 3. Package-by-Package Layout

### 3.1 `xor-llm` — Core LLM Library (unchanged)

```
Package: xorllm (package xorllm)

Files:
  types.go              — Core data types (ContentBlock, Message, Request, Response, Usage, Role, Tool)
  provider.go           — Provider interface + ProviderRegistry (interface)
  thinking.go           — ThinkingLevel enum + ThinkingConfig + provider budget maps
  model.go              — Model struct + Cost struct
  model_registry.go     — ModelRegistry (interface) + bundled model definitions

Internal packages:
  token/counter.go      — TokenCounter (optional estimate; provider API is source of truth)
  util/uuid.go          — UUID v4 via crypto/rand

Provider packages:
  anthropic/provider.go — Provider impl for Anthropic Messages API
  openai/provider.go    — Provider impl for OpenAI Responses API
  google/provider.go    — Provider impl for Google Gemini API
```

### 3.2 `xor-agent` — Agent Framework

```
Package: xoragent (package xoragent)

Files:
  agent.go              — Agent struct (core event loop, Prompt(), Shutdown(), state transitions)
  agent_option.go       — AgentOption functional type + WithXxx() constructors
  lifecycle.go          — Lifecycle interface, LifecycleGroup
  system_prompt.go      — SystemPrompt builder
  config.go             — AgentConfig, ToolSetConfig structs
  compaction.go         — Compaction logic
  compaction_watcher.go — Background compaction goroutine

Subpackages:
  session/              — Session management (JSONL store, entries, tree)
  tools/                — Full tool system (7 built-in tools + infrastructure)
  extension/            — **12 files** (types, manager, client, protocol, discovery, build, ship, goroutines, watcher, embed)
  skills/               — Skill loader
  sandbox/              — Sandbox provider interface + local implementation
```

### 3.3 `xor-extension` — Extension SDK Module (NEW Pass 3)

```
Package: sdk (package sdk)

Files:
  serve.go              — Serve() entry point — blocks reading stdin JSONL until shutdown
  extension.go          — Extension struct, Tool struct, Hook struct, Command struct
  context.go            — Context type with Exec(), ReadFile(), WriteFile(), Fetch(), Log(), Progress(), Config()
  protocol.go           — SDK-side JSONL protocol handling (decode requests, encode responses)
  result.go             — Result, TextResult, JSONResult, ErrorResult, MultiResult builders

Dependencies:
  go.mod                — module github.com/earendil-works/xor/xor-extension, go 1.24, zero external deps
```

### 3.4 `xor-cli` — CLI Layer

```
Package: main (package main in root)
         xorcli (package xorcli for library access)

Files:
  main.go               — Entry point, signal-aware, LifecycleGroup dispatch
  options.go            — xorcli.Option type + WithEmbeddedProfile/Extensions/Runsc/Rootfs
  self_test.go          — --self-test flag for shipped binaries
  flags.go              — CLIFlags struct + ParseFlags()
  config.go             — Config struct + LoadConfig() (4-layer resolution)
  build_plan.go         — BuildPlan struct + PlanFromConfig()
  theme.go              — Theme loading/rendering
  retry.go              — Retry logic
  message_queue.go      — Steering + follow-up queue

Subpackages:
  config/               — Config → constructor options mapping
  modes/                — Mode implementations (interactive, print, json, rpc)
  tui/                  — **18 files across 6 directories** (app, editor, view, messages, commands, overlay)
  profiles/             — Profile system (load, merge, lock, ship pipeline)
```

---

## 4. Key Interfaces & Types

**⟵ UPDATED Pass 3:** ToolRegistry now includes `Unregister()` for extension lifecycle. ExtensionManager has full 3-goroutine lifecycle spec. TUI adds 30 Msg types and 6 Model types.

### 4.1 `xor-llm` — Provider & Registry Interfaces (unchanged)

```go
type Provider interface {
    Name() string
    Complete(ctx context.Context, req *Request) (*Response, error)
    CompleteStream(ctx context.Context, req *Request) (<-chan StreamEvent, error)
    Models() ([]Model, error)
}

type ProviderRegistry interface {
    Register(p Provider) error
    Get(name string) (Provider, error)
    Providers() map[string]Provider
    ListModels() ([]Model, error)
}

func NewProviderRegistry(providers ...Provider) ProviderRegistry

type ModelRegistry interface {
    Register(model Model) error
    Find(provider, id string) (*Model, error)
    List() []Model
    ListByProvider(provider string) []Model
    Resolve(pattern string) (*Model, error)
}

func NewModelRegistry(models ...Model) ModelRegistry
```

### 4.2 Agent, Options & Lifecycle (unchanged from Pass 2)

```go
type Agent struct { /* unexported */ }
func NewAgent(provider xorllm.Provider, opts ...AgentOption) (*Agent, error)
type AgentOption func(*agentConfig) error

func (a *Agent) Prompt(ctx context.Context, input string) (*xorllm.Response, error)
func (a *Agent) Steer(ctx context.Context, input string) error
func (a *Agent) State() AgentState
func (a *Agent) Shutdown(ctx context.Context) error
func (a *Agent) Compact(ctx context.Context, instructions string) error

type AgentState int32  // atomic
const (
    StateIdle       AgentState = 0
    StateThinking   AgentState = 1
    StateExecuting  AgentState = 2
    StateCompacting AgentState = 3
    StateError      AgentState = 4
)

type Lifecycle interface {
    Start(ctx context.Context) error
    Stop(ctx context.Context) error
}

type LifecycleGroup struct { /* unexported */ }
func NewLifecycleGroup() *LifecycleGroup
func (g *LifecycleGroup) Add(lc Lifecycle)
func (g *LifecycleGroup) StartAll(ctx context.Context) error
func (g *LifecycleGroup) Shutdown(ctx context.Context) error
```

### 4.3 Tool System (Pass 2 base + Unregister in registry)

```go
type ToolDefinition struct {
    Name          string
    Label         string
    Description   string
    Parameters    map[string]any
    ExecutionMode ExecutionMode
    Execute       ToolExecuteFn
}

type AgentTool struct {
    Definition  ToolDefinition
    ToolCallID  string
    Renderer    ToolRenderer
}

type ToolExecuteFn func(ctx context.Context, params map[string]any) (*ToolResult, error)

type ToolRegistry interface {
    Register(def ToolDefinition) error
    Unregister(name string) error         // **⟵ Pass 3: needed by extension lifecycle**
    Get(name string) (AgentTool, bool)
    GetAll() []AgentTool
}

func NewToolRegistry() ToolRegistry

type ToolSetConfig struct {
    Cwd       string
    ReadOps   ReadOperations
    WriteOps  WriteOperations
    EditOps   EditOperations
    BashOps   BashOperations
    GrepOps   GrepOperations
    FindOps   FindOperations
    LsOps     LsOperations
    AllowBash bool
    Sandbox   SandboxProvider
}

func RegisterAllTools(registry ToolRegistry, cfg ToolSetConfig) error
```

### 4.4 Operations Interfaces (unchanged)

```go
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

type GrepOperations interface {
    IsDirectory(absolutePath string) (bool, error)
    ReadFile(absolutePath string) (string, error)
}

type FindOperations interface {
    Exists(absolutePath string) (bool, error)
    Glob(pattern string, cwd string, opts GlobOptions) ([]string, error)
}

type LsOperations interface {
    Exists(absolutePath string) (bool, error)
    Stat(absolutePath string) (FileInfo, error)
    Readdir(absolutePath string) ([]string, error)
}
```

### 4.5 Extension System — Core Types (REPLACED Pass 3)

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
    Name    string
    Type    ExtensionType
    Source  string
    Binary  string
    Cmd     *exec.Cmd
    Client  *Client
    Caps    ExtensionCapabilities

    // Internal
    inputCh    chan []byte
    responseCh chan *Response
    readyCh    chan struct{}
    alive      atomic.Bool
    ctx        context.Context
    cancel     context.CancelFunc
    mu         sync.Mutex
}

type ExtensionState int32 // atomic
const (
    StateUnknown  ExtensionState = 0
    StateLoading  ExtensionState = 1
    StateRunning  ExtensionState = 2
    StateStopping ExtensionState = 3
    StateStopped  ExtensionState = 4
    StateError    ExtensionState = 5
)

type ExtensionManager struct {
    registry   ToolRegistry            // injected
    extensions map[string]*ManagedExtension
    config     ExtensionConfig
    rootCtx    context.Context
    mu         sync.RWMutex
    state      atomic.Int32
    sourceDirs []string
    discoverMu sync.Mutex
    discovered map[string]DiscoveredExt
}

type ExtensionConfig struct {
    ExtensionsDir   string
    ProjectDir      string
    ShipExtensions  []string
    CacheDir        string
    WatchExtensions bool
    DevMode         bool
}

func NewExtensionManager(registry ToolRegistry, cfg ExtensionConfig, opts ...ExtensionOption) (*ExtensionManager, error)

func (m *ExtensionManager) Load(name string) error
func (m *ExtensionManager) Start(ctx context.Context, name string) error
func (m *ExtensionManager) StartAll(ctx context.Context) error
func (m *ExtensionManager) Stop(ctx context.Context, name string) error
func (m *ExtensionManager) Reload(ctx context.Context, name string) error
func (m *ExtensionManager) Shutdown(ctx context.Context) error
func (m *ExtensionManager) List() []ManagedExtension
```

### 4.6 Extension JSONL Protocol (NEW Pass 3)

```go
// Envelope — wire format for every JSONL message
type Envelope struct {
    ID     string          `json:"id"`               // correlation id
    Method string          `json:"method,omitempty"` // present on requests
    Params json.RawMessage `json:"params,omitempty"`
    Result json.RawMessage `json:"result,omitempty"`
    Error  *ErrorObj       `json:"error,omitempty"`
}

type ErrorObj struct {
    Code    int    `json:"code"`
    Message string `json:"message"`
    Data    any    `json:"data,omitempty"`
}

// Method constants
const (
    MethodInitialize = "initialize"
    MethodToolsCall  = "tools/call"
    MethodHooksFire  = "hooks/fire"
    MethodShutdown   = "shutdown"
    MethodServerInfo = "server/info"
)

// Error codes
const (
    ErrCodeParse          = -32700
    ErrCodeInvalidRequest = -32600
    ErrCodeMethodNotFound = -32601
    ErrCodeInternal       = -32603
    ErrCodeInitFailed     = 100
    ErrCodeToolNotFound   = 101
    ErrCodeToolExecution  = 102
    ErrCodeUnsupported    = 103
)

// Protocol version
const ProtocolVersion = "xor-2026-06-04"

// Client — JSONL request correlation
type Client struct {
    pending sync.Map  // map[string]chan *Response
    mu      sync.Mutex
    nextID  int64     // atomic
}

func (c *Client) Call(ctx context.Context, method string, params any) (*Response, error)
func (c *Client) dispatch(id string, raw json.RawMessage)
```

### 4.7 Extension SDK Types (NEW Pass 3)

```go
// SDK surface (xor-extension/sdk/)
package sdk

func Serve(ext *Extension)   // blocks on stdin JSONL

type Extension struct {
    Name        string
    Version     string
    Tools       []Tool
    Hooks       []Hook
    Commands    []Command
    Render      RenderHandler
    OnInitialize func(ctx context.Context, config map[string]any) error
}

type Tool struct {
    Name        string
    Description string
    Schema      map[string]any
    Execute     func(ctx Context, args map[string]any) (*Result, error)
}

type Hook struct {
    Event   string   // "before_tool", "after_tool", etc.
    Handler func(ctx Context, event *Event) error
}

type Command struct {
    Name        string
    Description string
    Args        []string
    Execute     func(ctx Context, args []string) (*Result, error)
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

### 4.8 Session (unchanged)

```go
type SessionID string

type Session struct {
    ID        SessionID
    Version   int
    CreatedAt time.Time
    UpdatedAt time.Time
    Cwd       string
    Entries   []Entry
    LeafID    string
    Name      string
}

type SessionStore interface {
    Create(cwd string) (*Session, error)
    Open(path string) (*Session, error)
    Save(session *Session) error
    List(cwd string) ([]SessionID, error)
    ContinueRecent(cwd string) (*Session, error)
    Close() error
}
```

### 4.9 Sandbox Provider (unchanged)

```go
type SandboxProvider interface {
    Name() string
    Capabilities() Capabilities
    Execute(ctx context.Context, command Command, opts ExecuteOptions) (*Result, error)
}

type Capabilities struct {
    Network       string
    Writable      bool
    Platforms     []string
    Mounts        bool
    UserNamespace bool
    Tags          []string
}
```

### 4.10 Hooks (unchanged)

```go
type Hooks struct {
    BeforeTool    []func(ctx context.Context, td *ToolDefinition) error
    AfterLLMCall  []func(ctx context.Context, req *Request, resp *Response) error
    OnError       []func(ctx context.Context, err error) error
}

type HookRegistry interface {
    RegisterBeforeTool(f func(ctx context.Context, td *ToolDefinition) error)
    RegisterAfterLLMCall(f func(ctx context.Context, req *Request, resp *Response) error)
    RegisterOnError(f func(ctx context.Context, err error) error)
    Compile() *Hooks
}
```

### 4.11 Configuration & BuildPlan (Pass 2 base + options.go)

```go
type Config struct {
    Provider    string                    `yaml:"provider"`
    Model       string                    `yaml:"model"`
    Thinking    string                    `yaml:"thinking"`
    APIKey      string                    `yaml:"apiKey"`
    Session     SessionConfig             `yaml:"session"`
    Compaction  CompactionConfig          `yaml:"compaction"`
    Agent       AgentConfig               `yaml:"agent"`
    Theme       string                    `yaml:"theme"`
    Providers   map[string]ProviderConfig `yaml:"providers"`
    Extensions  map[string]ProfileExtension `yaml:"extensions"`  // per-profile ext config
}

type CLIFlags struct {
    PrintMode      bool
    JSONMode       bool
    RPCMode        bool
    Provider       string
    Model          string
    Thinking       string
    Tools          []string
    Continue       bool
    Resume         bool
    Session        string
    Fork           string
    NoSession      bool
    NoContextFiles bool
    Verbose        bool
    Version        bool
    Help           bool
    Files          []string
    Messages       []string
}

type BuildPlan struct {
    ProviderOpts []ProviderOption
    AgentOpts    []AgentOption
    ToolOpts     ToolSetConfig
    ExtOpts      []ExtensionOption
    SessionOpts  []SessionOption
    Mode         RunMode
}

func PlanFromConfig(cfg *Config, flags *CLIFlags) (*BuildPlan, error)
```

### 4.12 TUI — Key Msg Types (NEW Pass 3 — 30 types, 6 modeled)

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
```

### 4.13 TUI — Root Model (NEW Pass 3)

```go
type AppModel struct {
    // Sub-models
    editor     EditorModel
    messages   MessageListModel
    footer     FooterModel
    thinking   ThinkingIndicator
    overlay    OverlayManager

    // Agent connection
    bridge     *AgentBridge
    state      AgentState

    // Queue
    queue      MessageQueue

    // Theme
    theme      *Theme
    styles     *AppStyles

    // Layout
    width      int
    height     int
}
```

### 4.14 xorcli.Option Types (NEW Pass 3)

```go
// xor-cli/options.go
type Option func(*opts)

func WithEmbeddedProfile(yaml string) Option
func WithEmbeddedExtensions(fs embed.FS) Option
func WithEmbeddedRunsc(binary []byte, platform string) Option
func WithEmbeddedRootfs(tarGz []byte) Option
```

---

## 5. Suggested Go Libraries

**⟵ UPDATED Pass 3:** Added Cobra recommendation. All libraries remain pure Go (no cgo).

### 5.1 Final Library Table

| Library | Module Path | Purpose | When to Add | CGO? |
|---------|-------------|---------|-------------|------|
| **YAML v3** | `gopkg.in/yaml.v3` | Configuration parsing | Phase 1 | Pure Go |
| **Bubble Tea** | `github.com/charmbracelet/bubbletea` | TUI framework | Phase 7 | Pure Go |
| **Bubbles** | `github.com/charmbracelet/bubbles` | TUI components (textarea, viewport, spinner, list) | Phase 7 | Pure Go |
| **Lip Gloss** | `github.com/charmbracelet/lipgloss` | Style definitions | Phase 7 | Pure Go |
| **Glamour** | `github.com/charmbracelet/glamour` | Markdown rendering | Phase 7 | Pure Go |
| **Chroma** | `github.com/alecthomas/chroma/v2` | Syntax highlighting (transitive via glamour) | Phase 7 | Pure Go |
| **Go Diff** | `github.com/hexops/gotextdiff` | Unified diff for edit tool | Phase 4 | Pure Go |
| **Fsnotify** | `github.com/fsnotify/fsnotify` | Hot-reload extensions + theme | Phase 5 | Pure Go (syscall) |
| **errgroup** | `golang.org/x/sync/errgroup` | Goroutine pools with error propagation | Phase 3 | Pure Go |
| **singleflight** | `golang.org/x/sync/singleflight` | Deduplicate concurrent file reads | Phase 4 | Pure Go |
| **multierr** | `go.uber.org/multierr` | Collect multiple errors without loss | Phase 3 | Pure Go |

### 5.2 Cobra Adoption Decision

| Decision | Rationale |
|----------|-----------|
| **Start with FlagSet** for Phases 1-9 | Simpler initial setup, no extra dependency for simple flags like `-p`, `--model`, `--provider` |
| **Adopt Cobra in Phase 9/10** | `xor ship` has 9+ flags (profile, output, target, compress, no-sandbox, cache-image, extension, verbose, version). Cobra provides help generation, completion, and structured subcommand flag hierarchy. This crosses the threshold identified in the first-cut plan. |

### 5.3 Libraries NOT Chosen — Rationale

| Avoided Lib | Why | Alternative |
|-------------|-----|-------------|
| `google/uuid` | <40 lines with `crypto/rand`; saves a dependency | `xor-llm/util/uuid.go` |
| `pkouki/tiktoken-go` | Provider API returns token counts; local estimate is a nice-to-have | Provider API response |
| `go-diff/sergi` | Heavy; gotextdiff is cleaner | `hexops/gotextdiff` |
| Viper | Heavy for xor's 4-layer config | Custom YAML + overrides |
| Provider SDKs | Avoid cgo/versioning pain | Raw `net/http` |

### 5.4 CGO Audit

**All chosen libraries are pure Go.** No cgo required. This is correct for xor's "prefer native Go standard library over cgo" constraint.

### 5.5 UUID Utility (unchanged)

```go
// xor-llm/util/uuid.go — no external dependency
func NewUUID() string {
    b := make([]byte, 16)
    rand.Read(b)
    b[6] = (b[6] & 0x0f) | 0x40   // UUID v4
    b[8] = (b[8] & 0x3f) | 0x80
    return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
```

---

## 6. Dependency Injection Pattern

**⟵ UPDATED Pass 3:** Wire diagram now includes ExtensionManager constructing Extension SDK. Added full composition root example with embedded assets.

### Philosophy: Explicit Constructors, No Global State

xor uses **explicit wiring via constructor functions**. No global registries, no `init()` functions, no singletons.

**Required dependencies as typed parameters. Optional config via functional options.**

```go
// GOOD — required deps are typed params, optional stuff via options
func NewAgent(provider xorllm.Provider, opts ...AgentOption) (*Agent, error)

// BAD — everything in one opaque struct
func NewAgent(provider xorllm.Provider, opts AgentOptions) *Agent
```

### Provider Resolution: Compile-Time Switch (Preferred)

Rather than a runtime registry lookup, use a compile-time switch for known providers:

```go
func resolveProvider(cfg *Config, plan *BuildPlan) (xorllm.Provider, error) {
    switch cfg.Provider {
    case "anthropic":
        return anthropic.NewProvider(anthropic.Config{
            APIKey: cfg.Providers["anthropic"].APIKey,
        }), nil
    case "openai":
        return openai.NewProvider(openai.Config{...}), nil
    case "google":
        return google.NewProvider(google.Config{...}), nil
    default:
        return nil, fmt.Errorf("unknown provider: %s", cfg.Provider)
    }
}
```

### Wiring at the CLI Layer — Full Example

```go
// xor-cli/main.go (composition root)
func run(ctx context.Context) (err error) {
    ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
    defer cancel()

    // 1. Parse flags & load config (4-layer merge)
    flags, _ := ParseFlags(os.Args[1:])
    cfg, _ := LoadConfig(getCwd(flags), flags)
    plan, _ := PlanFromConfig(cfg, flags)

    // 2. Provider + model
    provider := resolveProvider(cfg, plan)
    modelReg := xorllm.NewModelRegistry(bundledModels...)
    model, _ := modelReg.Resolve(cfg.Model)

    // 3. Tools
    toolReg := xoragent.NewToolRegistry()
    RegisterAllTools(toolReg, plan.ToolOpts)

    // 4. Session
    var store xoragent.SessionStore
    var sess *xoragent.Session
    if !flags.NoSession {
        store = session.NewJSONLStore(cfg.Session.Dir)
        sess, _ = resolveSession(store, flags, getCwd(flags))
    }

    // 5. Lifecycle group
    lifecycle := xoragent.NewLifecycleGroup()

    // 6. Extensions (inject ToolRegistry)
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

    // 8. Start all
    lifecycle.StartAll(ctx)

    // 9. Dispatch mode
    err = dispatchMode(ctx, flags, agent)

    // 10. Shutdown in reverse order
    shutdownCtx, shutdownCancel := context.WithTimeout(ctx, 10*time.Second)
    defer shutdownCancel()
    lifecycle.Shutdown(shutdownCtx)
    return err
}
```

### SDK Mode (Library Embeddability)

The DI design must allow embedding xor in user code in <20 lines — unchanged from Pass 2.

### Validation at Wiring Time

```go
func (c *agentConfig) Validate() error {
    if c.model.ID == "" { return fmt.Errorf("agent: no model specified") }
    if c.tools == nil    { return fmt.Errorf("agent: no tools configured") }
    return nil
}
```

### Why Not Global State — Reference Table (unchanged)

| Anti-Pattern | xor Approach |
|-------------|-------------|
| `init()` registration | Constructor functions |
| Package-level `DefaultProvider` | Explicit wiring in `run()` |
| `context.WithValue` deps | Explicit struct fields in functional options |
| Global service locator | Local registries + compile-time switch |
| `sync.Once` singletons | `NewXxx()` constructors |

---

## 7. Concurrency Model

**⟵ UPDATED Pass 3:** Extension system adds 3 lifecycle goroutines per extension + 1 hot-reload watcher. Full lifecycle diagram extended.

### Architecture Diagram

```
┌────────────────────────────────────────────────────────────────────┐
│                       main goroutine                                │
│  (signal handling → LifecycleGroup.StartAll → dispatch mode)        │
│  ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, SIGTERM)    │
└─────────────┬──────────────────────────────────────────────────────┘
              │
              ▼
┌────────────────────────────────────────────────────────────────────┐
│                TUI goroutine (Bubble Tea tea.Program)                │
│  - Owns the screen (main goroutine for Bubble Tea)                 │
│  - Sends user input via tea.Cmd → tea.Msg to agent bridge         │
│  - Receives render events on AgentOutputCh                         │
│  - On quit → cancel root context                                   │
└─────────────┬──────────────────────────────────────────────────────┘
              │ AgentInputCh  │ AgentOutputCh
              ▼               │
              ┌───────────────▼──────────────────────────────────────┐
              │              Agent goroutine                          │
              │  (single-threaded event loop via select)              │
              │                                                       │
              │  for { select {                                       │
              │    case input := <-inputCh:           → build msg     │
              │    case event := <-streamCh:          → accumulate    │
              │    case result := <-toolResultCh:     → add result    │
              │    case msgs := <-compactCh:          → replace msgs  │
              │    case ext := <-extReadyCh:          → reg tools     │
              │    case <-ctx.Done():                 → flush session │
              │  }}                                                   │
              └──┬───────────────┬────────────────────┬──────────────┘
                 │               │                    │
                 ▼               ▼                    ▼
        ┌────────────┐  ┌──────────────┐  ┌──────────────────────┐
        │  streamCh   │  │ toolResultCh │  │ compactCh             │
        │  (chan      │  │ (chan        │  │ (chan []Message,     │
        │  StreamEvent│  │  ToolResult) │  │  buf=1)               │
        └──────┬──────┘  └──────┬────────┘  └──────────┬───────────┘
               │               │                       │
               ▼               ▼                       │
        ┌──────────────┐  ┌──────────────┐            │
        │ LLM Provider │  │ Tool Worker  │            │
        │ goroutine    │  │ Pool         │            │
        │ (1 per call) │  │ (bounded     │            │
        └──────────────┘  │  semaphore)  │            │
                          │  min(4, CPUs)│            │
                          └──────┬───────┘            │
                                 │                    ▼
                          ┌────────────────┐  ┌──────────────────┐
                          │ File Mutation  │  │ Compaction       │
                          │ Queue          │  │ Watcher          │
                          │ (per-file      │  │ goroutine        │
                          │  serial chan)  │  │ Tick every 50ms  │
                          └────────────────┘  └──────────────────┘
```

### Extension Subprocess Lifecycle — 4 Goroutines per Extension (NEW Pass 3)

```
Extension Manager goroutine (1)
  │
  ├── Extension A:
  │     ├── stdin writer goroutine   (reads inputCh, writes stdin pipe)
  │     ├── stdout reader goroutine  (reads stdout pipe, dispatches to pending map)
  │     ├── health monitor goroutine (watches stderr pipe, sets alive=false on EOF)
  │     └── hot-reload watcher goroutine (fsnotify, cancel+restart on source change)
  │
  ├── Extension B: (same 4 goroutines)
  │
  └── ...
```

Each goroutine exits when its context is cancelled or the subprocess dies.

### Channel Type Specification

| Channel | Direction | Buffer | Producers | Consumer | Purpose |
|---------|-----------|--------|-----------|----------|---------|
| `AgentInputCh` | send-only from TUI | 1 | TUI goroutine | Agent goroutine | User text + signals |
| `AgentOutputCh` | receive-only in TUI | 16 | Agent goroutine | TUI goroutine | Token stream + state events |
| `StreamCh` | send-only from provider | 16 | Provider goroutine | Agent goroutine | LLM response tokens |
| `ToolResultCh` | send-only from pool | len(toolCalls) | Tool worker pool | Agent goroutine | Per-tool results |
| `CompactionDoneCh` | send-only from compaction | 1 | Compaction goroutine | Agent goroutine | Compacted message slice |
| `ExtensionReadyCh` | send-only from ext mgr | N | Extension manager | Agent goroutine | New/updated extension tools |
| `ExtInputCh` | per extension | 32 | Client.Call | stdin writer goroutine | Outgoing JSONL to ext subprocess |
| `ExtResponseCh` | per extension | 32 | stdout reader goroutine | Client.dispatch | Incoming JSONL from ext subprocess |

### Concurrency Safety Rules (updated with extension map)

| Resource | Protection | Rationale |
|----------|-----------|-----------|
| `[]Message` | Single-agent-goroutine access only | No concurrent writes |
| `AgentState` | `atomic.Int32` | Lock-free reads for TUI footer |
| Session store writes | `*Session` methods → file lock | Only one write at a time |
| Tool execution | Bounded semaphore + mutation queue | Parallel-safe same-file edits |
| Extension map | `ExtensionManager.mu` (RWMutex) | Read-heavy, rare mutations |
| Extension pending map | `Client.pending` (`sync.Map`) | Concurrent tool calls per extension |
| Tool results | Channel, processed in agent goroutine | No shared state on return |

### Goroutine Lifecycle Summary

```
Goroutine               | Count                          | Exit Condition
-------------------------|--------------------------------|-------------------------
main                     | 1                              | Return from dispatchMode
TUI (Bubble Tea)         | 1                              | tea.Program.Run returns
Agent event loop         | 1                              | ctx.Done() → flush + save
LLM provider (per call)  | 1 per Prompt() call            | streamCh closed or ctx.Done()
Tool worker pool         | min(0,min(4,numCPU))           | All tools done or ctx.Done()
File mutation (per file) | 1 per actively-used file path  | Queue idle for >5s
Compaction watcher       | 1                              | ctx.Done()
Extension stdin writer   | 1 per active extension         | ctx.Done() or process exit
Extension stdout reader  | 1 per active extension         | ctx.Done() or process exit
Extension health monitor | 1 per active extension         | ctx.Done()
Hot-reload watcher       | 1 per active extension         | ctx.Done() (fresh ctx on reload)
Theme watcher            | 1                              | ctx.Done()
```

**Total steady state:** ~8 goroutines + 4 per extension + N tool workers.

### Shutdown Sequence

```
1. Cancel root context           → signals all ctx.Done() listeners
2. Close TUI (tea.Program.Quit) → stops producing AgentInputCh events
3. Cancel agent context          → agent loop exits, stops accepting new turns
4. Drain tool pool               → wait for running tools (with deadline)
5. Kill extension processes      → SIGTERM → SIGKILL (1s grace)
6. Flush session to disk         → serializes messages
7. Close session file            → fsync, close
```

This ordering is encoded in the `LifecycleGroup.Shutdown` reverse-order loop.

### Panic Recovery (unchanged)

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

Use for: tool pool tasks, extension lifecycle goroutines, compaction watcher, theme watcher.

### TUI ↔ Agent Bridge (Pass 3 refinement)

```go
// AgentCmd wraps agent.Prompt() as a tea.Cmd
func AgentCmd(agent *xoragent.Agent, input string) tea.Cmd {
    return func() tea.Msg {
        response, err := agent.Prompt(context.Background(), input)
        if err != nil { return AgentErrorMsg{Err: err} }
        return AgentResponseMsg{Response: response}
    }
}

// RunOutputBridge — goroutine reads AgentOutputCh → program.Send()
func RunOutputBridge(program *tea.Program, agent *xoragent.Agent) {
    go func() {
        for event := range agent.OutputCh() {
            switch e := event.(type) {
            case xoragent.StreamTokenEvent:
                program.Send(StreamTextMsg{Token: e.Token})
            case xoragent.StateChangeEvent:
                program.Send(AgentStateMsg{State: e.State})
            // ... tool use/result, token usage events
            }
        }
    }()
}
```

### JSONL Client Request Correlation (extension system)

```go
func (c *Client) Call(ctx context.Context, method string, params any) (*Response, error) {
    id := c.nextID()
    ch := make(chan *Response, 1)
    c.pending.Store(id, ch)
    defer c.pending.Delete(id)

    // Write JSONL to stdin: {"id": id, "method": method, "params": params}
    env := Envelope{ID: id, Method: method, Params: paramsJSON}
    c.inputCh <- envBytes               // → stdin writer goroutine

    select {
    case resp := <-ch:
        return resp, nil
    case <-ctx.Done():
        return nil, ctx.Err()
    }
}

func (c *Client) dispatch(id string, raw json.RawMessage) {
    val, ok := c.pending.Load(id)
    if !ok { return }       // stale/notification
    ch := val.(chan *Response)
    // parse envelope → ch <- resp
}
```

---

## 8. Error Handling Patterns

*(Unchanged from Pass 2 — typed error hierarchy, retry policy, recovery rules.)*

### Typed Error Hierarchy

```go
type ProviderError struct {
    Provider   string
    StatusCode int
    Body       string
    Retryable  bool
}

type RateLimitError struct {
    Provider   string
    RetryAfter time.Duration
}

type TransientError struct{ Err error }
type ToolError struct {
    Name  string
    Cause error
}
type SessionError struct {
    Op    string
    Path  string
    Cause error
}
type CompileError struct {           // NEW Pass 3: extension compilation
    Name   string
    Err    error
    Stderr string
}
```

### Retry Policy (unchanged)

```go
type RetryConfig struct {
    Enabled      bool
    MaxAttempts  int
    BaseDelayMs  int
    MaxDelayMs   int
}
```

### Multi-Error Aggregation

```go
import "go.uber.org/multierr"

var shutdownErr error
for _, ext := range m.extensions {
    shutdownErr = multierr.Append(shutdownErr, ext.Stop(ctx))
}
return shutdownErr
```

### Recovery Rules (updated with extension errors)

| Error Type | Action | Recovery |
|-----------|--------|----------|
| HTTP 429 (rate limit) | Retry with backoff | Up to `MaxAttempts` |
| HTTP 529 (overloaded) | Retry with backoff | Up to `MaxAttempts` |
| HTTP 5xx | Retry | Up to `MaxAttempts` |
| HTTP 4xx (other) | Report to user, stop | No retry |
| Connection error | Retry | Up to `MaxAttempts` |
| Tool error (isError=true) | Show to LLM, continue loop | LLM decides next step |
| Tool error (Go error) | Log, fail the turn | User re-prompts |
| Compaction error | Skip compaction, continue | May overflow context |
| **Extension crash** | **stdout pipe EOF → alive=false → next call fails** | **Reload trigger or manual restart** |
| **Extension compile failure** | **CompileError returned, extension not loaded** | **Show TUI error banner** |
| Panic in tool | recover, log, report as error | Agent continues |

---

## 9. Extension System Implementation

**⟵ REPLACED Pass 3:** Complete redesign based on `docs/extension-system-design.md`. 12 files, JSON-RPC subprocess protocol, separate SDK module.

### 9.1 Architecture Overview

```
┌─────────────────────────────────────────────────────────┐
│               Xor Agent (main process)                   │
│                                                          │
│  ExtensionManager (injected: ToolRegistry)               │
│  ├── Load("~/.xor/extensions/code-review")              │
│  │   → go build -o cache/code-review ./...              │
│  │   → exec.Command(cache/code-review)                  │
│  │   → JSONL handshake (initialize)                     │
│  │   → register tools/hooks in ToolRegistry             │
│  ├── 4 goroutines per extension:                        │
│  │   ├── stdin writer  (inputCh → stdin pipe)           │
│  │   ├── stdout reader (stdout pipe → pending map)      │
│  │   ├── health monitor (stderr pipe → alive=false)     │
│  │   └── hot-relaod watcher (fsnotify → cancel+restart) │
│  └── On shutdown → SIGTERM each subprocess (1s → KILL)  │
│                                                          │
└─────────────────────────────────────────────────────────┘
                         │ stdin/stdout (JSONL)
                         ▼
┌─────────────────────────────────────────────────────────┐
│               Extension subprocess (Go binary)           │
│                                                          │
│  func main() {                                          │
│      sdk.Serve(&sdk.Extension{                          │
│          Name: "code-review",                           │
│          Tools: []Tool{...},                            │
│          Hooks: []Hook{...},                            │
│      })                                                 │
│  }                                                      │
│                                                          │
│  SDK (xor-extension/sdk/): zero external deps            │
│  - JSONL decode loop on stdin                           │
│  - Dispatches to registered tools/hooks                 │
│  - Context carries Exec(), ReadFile(), Fetch(), Log()   │
│  - Graceful shutdown on stdin EOF                       │
└─────────────────────────────────────────────────────────┘
```

### 9.2 Extension Discovery — 3-Tier Search

| Scope | Path | Priority | Example |
|-------|------|----------|---------|
| Project-local | `<project>/.xor/extensions/<name>/` | Highest | internal-audit |
| User-wide | `~/.xor/extensions/<name>/` | Medium | code-review, vuln-scan |
| Ship-embedded | `//go:embed` (compiled binary) | Lowest | sandbox-local, sandbox-docker |

**Algorithm:** Walk tiers in order. First match per name wins.

### 9.3 Wire Protocol (JSON-RPC-like)

```
// Agent → Extension (stdin)
→ {"id":"init-1","method":"initialize","params":{"protocolVersion":"xor-2026-06-04"}}
→ {"id":"exec-1","method":"tools/call","params":{"name":"code-review","arguments":{"path":"./main.go"}}}
→ {"id":"shutdown-1","method":"shutdown","params":{"reason":"user quit"}}

// Extension → Agent (stdout)
← {"id":"init-1","result":{"protocolVersion":"xor-2026-06-04","name":"code-review","version":"1.0.0","capabilities":{"tools":[{"name":"code-review",...}],"hooks":["before_tool","after_tool"]}}}
← {"id":"exec-1","result":{"content":[{"type":"text","text":"3 issues found"}],"isError":false}}
← {"id":"shutdown-1","result":{}}
```

| Method | Direction | Purpose |
|--------|-----------|---------|
| `initialize` | Agent → Ext | Handshake: negotiate protocol version, receive capabilities |
| `tools/call` | Agent → Ext | Execute a tool declared in capabilities |
| `hooks/fire` | Agent → Ext | Fire a lifecycle event (before_tool, after_tool) |
| `shutdown` | Agent → Ext | Graceful shutdown with reason |
| `server/info` | Ext → Agent | Out-of-band status/progress notification |

### 9.4 Extension Lifecycle (Start method)

```
1. exec.Command(ext.Binary) → start subprocess
2. Wire stdin/stdout/stderr pipes
3. Launch 4 goroutines:
   a. stdin writer:  reads ext.inputCh, writes JSONL to stdin pipe
   b. stdout reader: reads JSONL from stdout pipe, dispatches by id to pending map
   c. health monitor: reads stderr pipe, sets ext.alive = false on EOF
   d. hot-reload watcher: fsnotify events → m.Reload(name)
4. Perform handshake: Client.Call(ctx, "initialize", config)
5. Register capabilities: for each tool → ToolRegistry.Register()
6. Close ext.readyCh → signal "extension ready" to agent event loop
```

### 9.5 Error Isolation (4 levels)

| Level | Mechanism | Effect |
|-------|-----------|--------|
| Subprocess isolation | Separate OS process | Crash kills only the ext, agent sees pipe close |
| Context cancellation | `context.WithCancel()` per extension | All 4 goroutines exit cleanly |
| `alive` atomic | Health monitor detects stderr close | `alive.Store(false)` — agent stops routing to this ext |
| Tool wrapper | `makeExtensionToolExecutor()` catches errors | Returns `ToolResult{isError:true}` to LLM |

### 9.6 SDK Module (xor-extension/sdk/)

```
xor-extension/
├── go.mod           # module github.com/earendil-works/xor/xor-extension, go 1.24
│                    # zero external dependencies — stdlib only
├── sdk/
│   ├── serve.go     # Serve(ext *Extension) — blocks on stdin JSONL loop
│   ├── extension.go # Extension, Tool, Hook, Command structs
│   ├── context.go   # Context with Exec(), ReadFile(), WriteFile(), Fetch(), Log(), Progress(), Config()
│   ├── protocol.go  # SDK-side JSONL: decode requests, encode responses
│   └── result.go    # TextResult(), JSONResult(), ErrorResult(), MultiResult()
└── go.sum
```

### 9.7 Example Extension

```go
// ~/.xor/extensions/code-review/main.go
package main

import "github.com/earendil-works/xor/xor-extension/sdk"

func main() {
    sdk.Serve(&sdk.Extension{
        Name:    "code-review",
        Version: "1.0.0",
        Tools: []sdk.Tool{
            {
                Name:        "code-review",
                Description: "Run Go static analysis",
                Schema:      map[string]any{...},
                Execute: func(ctx sdk.Context, args map[string]any) (*sdk.Result, error) {
                    path, _ := args["path"].(string)
                    ctx.Log("reviewing %s", path)
                    out, _ := ctx.Exec(ctx.RequestContext(), "go vet "+path)
                    return sdk.TextResult(out), nil
                },
            },
        },
        OnInitialize: func(ctx context.Context, config map[string]any) error {
            return nil
        },
    })
}
```

### 9.8 Files Summary

| File | Purpose |
|------|---------|
| `xor-agent/extension/types.go` | ExtensionType, ManagedExtension, ExtensionCapabilities |
| `xor-agent/extension/manager.go` | ExtensionManager — lifecycle, StartAll, Shutdown, Reload |
| `xor-agent/extension/client.go` | JSONL Client — request correlation via sync.Map pending map |
| `xor-agent/extension/protocol.go` | Envelope types, method constants, error codes, params/results |
| `xor-agent/extension/discovery.go` | 3-tier discovery, compile, infer type from manifest |
| `xor-agent/extension/build.go` | compile(), CompileError, cache management |
| `xor-agent/extension/ship.go` | Ship mode embedding, ShipPlan, code generation |
| `xor-agent/extension/goroutines.go` | writeStdinLoop, readStdoutLoop, healthMonitor, GoRecovered |
| `xor-agent/extension/watcher.go` | fsnotify-based hot reload per extension |
| `xor-agent/extension/embed.go` | Ship-mode embedded extension extraction at runtime |
| `xor-extension/sdk/serve.go` | sdk.Serve() entry point — JSONL stdin loop |
| `xor-extension/sdk/extension.go` | sdk.Extension, sdk.Tool, sdk.Hook, sdk.Command, sdk.RenderHandler |
| `xor-extension/sdk/context.go` | sdk.Context — exec, readfile, fetch, log, progress, config |
| `xor-extension/sdk/protocol.go` | SDK-side JSONL decode/encode, method dispatch |
| `xor-extension/sdk/result.go` | TextResult, JSONResult, ErrorResult, MultiResult |

### 9.9 Implementation Milestones

| # | Deliverable | Effort |
|---|-------------|--------|
| 10.4.1 | `types.go` — types + constants | 0.5 day |
| 10.4.2 | `protocol.go` — Envelope, params/results, error codes | 1 day |
| 10.4.3 | `client.go` — Client with sync.Map pending map | 1 day |
| 10.4.4 | `goroutines.go` — 4 lifecycle goroutines + GoRecovered | 1 day |
| 10.4.5 | `discovery.go` — 3-tier search, compile, infer type | 1 day |
| 10.4.6 | `manager.go` — ExtensionManager + StartAll/Shutdown/Reload | 2 days |
| 10.4.7 | `watcher.go` — fsnotify hot reload | 0.5 day |
| 10.4.8 | `build.go` — compile function, CompileError | 0.5 day |
| 10.4.9 | `ship.go` + `embed.go` — ship embedding + code generation | 1 day |
| 10.4.10 | `xor-extension/sdk/` — sdk.Serve(), Extension, Tool, Context | 2 days |
| 10.4.11 | Tool registry integration (Register/Unregister wiring) | 0.5 day |
| 10.4.12 | Tests + integration test with subprocess | 2 days |

**Total: ~13 days** over 2 calendar weeks (Phase 10).

---

## 10. TUI Design

**⟵ NEW Pass 3:** Full TUI design based on `xor-tui-design.md`. 18 files, 6 subdirectories, component hierarchy, 3 event flow patterns.

### 10.1 Package Structure (18 files, 6 subdirectories)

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
│   ├── editor.go         # EditorModel, Init/Update/View, bubbles/textarea
│   ├── autocomplete.go   # @-fuzzy finder + /-slash command completion
│   ├── history.go        # ↑/↓ input history ring buffer (cap 200)
│   ├── shell.go          # !/!! shell command execution flow
│   └── image_paste.go    # Ctrl+V image paste (nice-to-have)

├── view/                 # Layout components
│   ├── main_view.go      # Overall layout: messages + input + footer
│   ├── messages.go       # MessageList component (markdown + code + tool boxes)
│   ├── footer.go         # FooterBar component (git, model, tokens, cost, thinking)
│   ├── thinking.go       # ThinkingIndicator (spinner + level-colored border)
│   └── sidebar.go        # File tree sidebar (overlay/popup)

├── messages/             # Rendering components
│   ├── message_list.go   # MessageListModel — scrollable list of entries
│   ├── markdown.go       # glamour markdown rendering wrapper
│   ├── tool_box.go       # ToolBox component (collapsible, color-coded)
│   ├── diff_box.go       # DiffHighlight component (green/red/gray)
│   └── image_rend.go     # Kitty/iTerm2 image protocol (nice-to-have)

├── commands/             # Command dispatch
│   ├── slash_cmd.go      # SlashCommand discovery + dispatch (/resume, /new, etc.)
│   ├── model_picker.go   # Ctrl+P model cycling
│   └── thinking_picker.go# Shift+Tab thinking level cycling

├── overlay/              # Modal overlays
│   ├── session_picker.go # /resume session picker overlay
│   ├── tree_view.go      # /tree navigation overlay
│   └── help_view.go      # Keybinding help overlay

└── theme.go              # 51→15 token style mapping → lipgloss styles
```

### 10.2 Component Hierarchy

```
tea.Program
└── AppModel (root)
    ├── EditorModel (editor/)
    │   ├── textarea.Model          ← bubbles/textarea
    │   ├── AutocompleteModel       ← @-file fuzzy + /-command completion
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
    │   └── CollapseState           ← per-tool-box collapse toggle
    │
    ├── FooterModel (view/footer.go)
    │   ├── cwd string
    │   ├── sessionName string
    │   ├── modelName string
    │   ├── tokenUsage TokenUsage
    │   ├── cost float64
    │   ├── thinkingLevel string
    │   ├── gitBranch string
    │   └── agentState AgentState    ← atomic.Int32 read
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
    │   ├── steering []string       ← queued steering msgs (Enter while busy)
    │   └── followUp []string       ← queued follow-up msgs (Alt+Enter)
    │
    └── Theme *Theme → AppStyles (15 lipgloss styles)
```

### 10.3 Event Flow Patterns

#### Pattern 1: User Input → Agent

```
User keystroke
    → tea.Program.Send(tea.KeyMsg)
    → AppModel.Update()
        ├── Enter (idle)      → AgentCmd(agent, input) → tea.Cmd
        ├── Enter (streaming) → append to MessageQueue.steering[]
        ├── Alt+Enter         → append to MessageQueue.followUp[]
        ├── Escape (streaming)→ CancelAgent()
        ├── Tab (at @ or /)   → autocomplete.Show()
        ├── Ctrl+P            → ModelCycleMsg
        ├── Shift+Tab         → ThinkingCycleMsg
        ├── Ctrl+G            → OpenExternalEditor()
        └── !/!! prefix       → ShellHandler → execute bash
```

#### Pattern 2: Agent → TUI (Streaming)

```
Agent goroutine → AgentOutputCh (buffered=16)
    → AgentBridge goroutine (RunOutputBridge)
    → program.Send(StreamEventMsg{...})
    → AppModel.Update()
        ├── StreamTextMsg{Token}        → append to last assistant msg
        ├── StreamToolUseMsg{Call}      → create tool box (pending)
        ├── StreamToolResultMsg{Result}  → update tool box (success/error)
        ├── AgentStateMsg{Thinking}     → show thinking indicator
        ├── AgentStateMsg{Executing}    → show spinner + tool status
        ├── AgentStateMsg{Compacting}   → show compaction indicator
        ├── AgentStateMsg{Idle}         → stop spinner, deliver queue
        └── TokenUsageMsg{Usage}        → update footer
```

#### Pattern 3: Queue Delivery

```
AgentState changes to Idle
    → AppModel checks MessageQueue
        ├── steering[] non-empty    → pop → AgentCmd(agent, msg)
        │                             → agent.Steer() (no new entry)
        ├── followUp[] non-empty    → pop → AgentCmd(agent, msg)
        │                             → agent.Prompt() (full turn)
        └── both empty              → return editor focus to user
```

### 10.4 Pi Feature → Bubble Tea Mapping

| Pi Feature | Implementation | Complexity |
|-----------|---------------|------------|
| Message editor | bubbles/textarea + custom completion layer | Medium |
| Output viewport | bubbles/viewport + SetContent() | Medium |
| Footer | Custom FooterModel with lipgloss.JoinHorizontal | Low |
| Thinking indicator | bubbles/spinner + lipgloss border color per level | Low |
| @ file completion | Custom AutocompleteModel — fuzzy match | Medium |
| Slash commands | Same autocomplete, different data source | Medium |
| Tool output boxes | Custom ToolBox — collapsible, color-coded | Medium |
| Diff highlighting | Line-by-line lipgloss green/red/gray | Low |
| Markdown rendering | glamour with dark/light theme | Low |
| Image rendering | Terminal escape sequences | High |
| Message queue | Steering/follow-up slices, idle-triggered | Low |
| Model cycling (Ctrl+P) | tea.KeyMsg → agent method call | Low |
| Thinking cycling (Shift+Tab) | Same pattern as model cycling | Low |
| Session picker overlay | Overlay interface + bubbles/list | Medium |
| Tree navigation overlay | Overlay interface + tree rendering | Medium |
| External editor (Ctrl+G) | tea.ExecCommand + ExternalEditorResultMsg | Medium |
| Shell commands (!/!!) | EditorModel prefix → ShellHandler | Medium |
| Theme hot-reload | fsnotify → program.Send(ThemeChangedMsg) | Medium |
| Image paste (Ctrl+V) | xclip/pbpaste → encode → append | High |
| Overlay components | Generic OverlayManager with Overlay interface | Medium |
| Custom footer | FooterModel composable — extension can replace | Medium |
| Keybinding hints | Hardcoded in constants.go + dim text | Low |

### 10.5 Slash Commands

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

### 10.6 Implementation Sequence (Phase 7)

| Step | File(s) | Testable |
|------|---------|----------|
| 7.1 | `theme.go` | Unit: theme → style mapping |
| 7.2 | `app.go`, `model.go`, `msg.go` | Unit: model init |
| 7.3 | `agent_cmd.go`, `agent_bridge.go` | Integration: mock agent → TUI |
| 7.4 | `editor/editor.go`, `editor/autocomplete.go`, `editor/history.go` | Manual: type, Shift+Enter, @ |
| 7.5 | `messages/message_list.go`, `messages/markdown.go` | Unit: assert rendered markdown |
| 7.6 | `view/footer.go` | Unit: footer string assertion |
| 7.7 | `view/thinking.go` | Visual: thinking state |
| 7.8 | `commands/slash_cmd.go` | Unit: cmd routing |
| 7.9 | `messages/tool_box.go` | Unit: tool box rendering |
| 7.10 | `overlay/session_picker.go` | Integration: resume flow |
| 7.11 | `view/sidebar.go` | Visual: toggle sidebar |
| 7.12 | `overlay/help_view.go` | Visual: /help |

### 10.7 Key Design Decisions

| Decision | Rationale |
|----------|-----------|
| **Single AgentCmd** wraps `agent.Prompt()`. Steering called directly. | Simplicity: one cmd factory, steering is direct method call |
| **Output bridge goroutine** calls `program.Send()` for stream events | `program.Send()` is documented thread-safe injection point |
| **Overlay via Overlay interface** | Isolates overlay logic; each overlay is self-contained |
| **Direct SetSize** on sub-models (not WindowSizeMsg re-propagation) | More predictable; avoids re-entrant Update cycle |
| **glamour** for markdown | Established Charm renderer. Risk: table rendering at narrow viewport widths |
| **Queue in AppModel** (not separate model) | Simple data structure; idle transition is natural trigger |

---

## 11. Ship / Build Pipeline

**⟵ REPLACED Pass 3:** 9-step pipeline based on `docs/PASS3-PACKAGING-SHIP.md` §7.

### 11.1 Pipeline Diagram

```
┌─────────────────────────────────────────────────────────────────────────┐
│                      xor ship --profile <name>                           │
├─────────────────────────────────────────────────────────────────────────┤
│                                                                          │
│  Step 1: Parse CLI                                                      │
│   ├── Flags: --profile, --target, --output, --compress, --no-sandbox    │
│   │         --cache-image, --extension, --verbose, --version            │
│   └── Validate: profile exists, targets valid                           │
│                                                                          │
│  Step 2: Resolve Profile                                                │
│   ├── resolveProfile(name) → follows extends chain → deep-merge         │
│   ├── Read extensions list from profile                                 │
│   ├── Read sandbox config from profile                                  │
│   └── Output: flattened *Profile (extends already resolved)            │
│                                                                          │
│  Step 3: Compile Extensions                                             │
│   ├── For each extension in profile.extensions:                         │
│   │   ├── Discover source directory (project → user → built-in)         │
│   │   ├── go build -o <cache>/<name>@<hash>                             │
│   │   ├── GOOS/GOARCH = target (cross-compile)                          │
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
│   ├── Create temp directory: ~/.xor/ship/<profile>-<timestamp>/         │
│   ├── go mod init github.com/ship/<name>                               │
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
│  Step 8: (Optional) UPX Compression                                    │
│   ├── upx --best --lzma <output>/<name> (need upx installed)            │
│   └── ~40-60% size reduction                                            │
│                                                                          │
│  Step 9: Cleanup                                                        │
│   ├── Remove temp generation directory                                  │
│   ├── Print success: binary size, targets, embedded assets             │
│   └── Output summary                                                     │
│                                                                          │
└─────────────────────────────────────────────────────────────────────────┘
```

### 11.2 Ship Flag Reference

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

### 11.3 Output Structure

```
./dist/
├── my-agent-linux-amd64          # ~45 MB (with runsc + rootfs)
├── my-agent-linux-arm64          # ~45 MB
├── my-agent-darwin-amd64         # ~15 MB (no runsc)
└── my-agent-windows-amd64.exe    # ~15 MB (no runsc)
```

### 11.4 Binary Size Budget

| Component | Size | Notes |
|-----------|------|-------|
| Go runtime + xor agent | ~15 MB | Compiled, stripped (-s -w) |
| Profile YAML | ~1 KB | Negligible |
| Per extension binary | ~5-10 MB | Go subprocess binary |
| runsc | ~30 MB | gVisor OCI runtime |
| OCI rootfs (alpine) | ~5 MB | Squashed tar.gz |
| Extra cached images | varies | Per --cache-image |

**Target sizes:** 15 MB (minimal) → 55-65 MB (sandbox + 2 extensions) → 20-30 MB (after UPX).

### 11.5 Extension Embedding Strategy

At ship time:
1. Extensions compiled as standalone Go binaries per target (`CGO_ENABLED=0`)
2. Compiled binaries stored in `extensions/` directory under generation tree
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

### 11.6 Profile Baking

Before embedding, the profile is **flattened** — all `extends` chains are resolved, resulting in a single YAML document. The embedded profile becomes the default for the shipped binary. The shipped binary still accepts `--profile` at runtime to override.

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
    // ... optional runsc/rootfs embedding ...
    xorcli.Run(ctx, opts...)
}
```

### 11.7 Ship Pipeline Use Cases

```bash
# 1. Minimal agent (no sandbox, no extensions)
xor ship --profile minimal --no-sandbox --output ./dist/micro-agent
# → ~15 MB

# 2. Secure coding agent for CI (Linux only)
xor ship --profile secure-coding --target linux/amd64 --compress
# → ~35 MB compressed

# 3. Data science agent with pre-cached images
xor ship --profile data-science \
    --cache-image python:3.12 \
    --output ./dist/ds-agent
# → ~150 MB

# 4. Multi-architecture for distribution
xor ship --profile default \
    --target linux/amd64,linux/arm64,darwin/amd64,darwin/arm64 \
    --output ./dist/release/
# → 4 binaries
```

### 11.8 Self-Test (`--self-test` flag)

Shipped binaries include a `--self-test` flag: extract embedded extensions, verify each responds to initialize, verify runsc (if sandbox mode), run short provider connectivity test, exit cleanly.

---

## 12. Directory Layout & Config Precedence

**⟵ NEW Pass 3:** Based on `docs/PASS3-PACKAGING-SHIP.md` §1-2.

### 12.1 Global Directories (`~/.xor/`)

```
~/.xor/
├── config.yaml              # Global user config (overrides built-in defaults)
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
│       ├── go.mod
│       └── go.sum
├── cache/
│   ├── extensions/          # Compiled extension binaries
│   │   ├── code-review@v1.0.0
│   │   └── vuln-scan@v1.2.0
│   └── oci/                 # OCI image cache (sandbox rootfs)
├── sessions/
│   └── <encoded-cwd-path>/  # Session storage per working directory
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

### 12.2 Project-Local Directories (`.xor/`)

```
.xor/
├── config.yaml               # Project-local config (overrides global)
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

### 12.3 Config Resolution: 4-Layer Merge

```
Layer 1: Built-in defaults   → compiled into xor binary (lowest priority)
Layer 2: Global config       → ~/.xor/config.yaml
Layer 3: Project config      → .xor/config.yaml (CWD walk up, stop at git root)
Layer 4: CLI flags           → -p, --model, --thinking, etc. (highest priority)
```

**Merge rules:** Scalars → higher wins; Lists → replace (no auto-merge); Maps → deep-merge; `null` → explicitly unset.

**Project config discovery:** Walk up from CWD, check `.xor/config.yaml` per directory, stop at filesystem root or `.git` boundary.

### 12.4 Config Precedence Summary Table

| Setting | Layer 1 (Built-In) | Layer 2 (~/.xor/) | Layer 3 (.xor/) | Layer 4 (CLI) |
|---------|-------------------|--------------------|-----------------|---------------|
| Config YAML | `xor binary embedded` | `~/.xor/config.yaml` | `.xor/config.yaml` | `--provider`, `--model` |
| Profiles | `embedded/*.yaml` | `~/.xor/profiles/` | `.xor/profiles/` | `--profile <name>` |
| Extensions | `/usr/local/lib/xor/extensions/` | `~/.xor/extensions/` | `.xor/extensions/` | `--extension <path>` |
| Skills | `/usr/local/lib/xor/skills/` | `~/.xor/skills/` + `~/.agents/skills/` | `.xor/skills/` + `.agents/skills/` | `--skill <path>` |
| Themes | `embedded/*.json` | `~/.xor/themes/` | `.xor/themes/` | `--theme <name>` |
| Sessions | — | `~/.xor/sessions/` | — | `--session <id>` |
| Extension cache | — | `~/.xor/cache/extensions/` | — | — |
| OCI cache | — | `~/.xor/cache/oci/` | — | — |

---

## 13. Profile System

**⟵ NEW Pass 3:** Based on `docs/PASS3-PACKAGING-SHIP.md` §3.

### 13.1 Profile Discovery Order

```
1. Built-in profiles   → compiled into xor binary via //go:embed
2. Global profiles     → ~/.xor/profiles/*.yaml
3. Project profiles    → .xor/profiles/*.yaml (alongside .xor/config.yaml)
4. CLI --profile flag  → selected from any of the above layers
5. Composite profile   → --profile a,b,c  (left-to-right deep-merge)
```

### 13.2 Profile Resolution Algorithm

```go
func resolveProfile(name string) (*Profile, error) {
    // 1. Check built-in first
    if p := findEmbedded(name); p != nil { return p, nil }

    // 2. Check project-local
    if p := findProjectProfile(name); p != nil { return resolveExtends(p) }

    // 3. Check global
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

### 13.3 Composite Profiles

```bash
xor --profile default,secure-coding,team-ci
```

Each profile's `extends` chain is resolved individually **before** the composite merge. The three flattened profiles are deep-merged left-to-right.

### 13.4 Ship Profile Resolution

When `xor ship --profile <name>` runs:
1. Profile resolved using same `resolveProfile()` algorithm
2. **Flattened** profile (extends already resolved) is embedded
3. Embedded profile becomes ship default
4. Shipped binary accepts `--profile` at runtime to override

### 13.5 Extension Lockfile

Add `extensions.lock` to ensure reproducible builds:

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

## 14. Testing Strategy

**⟵ UPDATED Pass 3:** Added TUI model unit tests (Bubble Tea test mode), extension integration test (subprocess), and TUI↔Agent bridge concurrency tests.

### 14.1 Test Layers

| Layer | Approach | Tools |
|-------|----------|-------|
| `xor-llm` types | Table-driven unit tests | `go test` |
| `xor-llm` providers | Integration tests with recorded responses | Golden files + `httptest` |
| `xor-agent` agent loop | Mock providers + scripted tool responses | `xortest.MockProvider` |
| `xor-agent` tools | Operations mocks + temp dirs | `xortest.MockReadOps` + `t.TempDir()` |
| `xor-agent` lifecycle | Mock Lifecycle components | `go test` + `errgroup` |
| `xor-agent` extension | Subprocess integration test | `os/exec` + temp binary |
| `xor-cli` config | YAML loading + merge tests | Golden files |
| `xor-cli` TUI | Model unit tests (send msgs, assert state) | Bubble Tea `tea.Program` test mode |
| `xor-cli` TUI↔Agent bridge | Concurrency tests for `atomic.Int32` | `go test -race` |
| `xor-cli` profiles | Profile merge + extends chain | Unit tests |
| `xor-cli` ship pipeline | Temp dir generation + binary existence | Integration test |

### 14.2 Mock Suite (`xortest/`)

```go
type MockProvider struct {
    NameFn           func() string
    CompleteFn       func(context.Context, *xorllm.Request) (*xorllm.Response, error)
    CompleteStreamFn func(context.Context, *xorllm.Request) (<-chan xorllm.StreamEvent, error)
    ModelsFn         func() ([]xorllm.Model, error)
}

func NewEchoProvider() *MockProvider { /* returns input as output */ }

type MockReadOps struct {
    ReadFileFn func(string) ([]byte, error)
    AccessFn   func(string) error
}
type MockWriteOps struct { ... }
type MockBashOps struct { ... }
```

### 14.3 TUI Model Unit Tests (NEW Pass 3)

```go
func TestAppModel_AgentResponse(t *testing.T) {
    m := NewAppModel(context.Background(), testTUIConfig())

    // Send an agent response via Update
    m, cmd := m.Update(AgentResponseMsg{
        Response: &xorllm.Response{
            Content: []xorllm.ContentBlock{{Text: "Hello!"}},
        },
    })

    // Assert state is Idle, message added
    assert.Equal(t, StateIdle, m.state)
    assert.Len(t, m.messages.entries, 1)
    assert.Nil(t, cmd) // no further cmd after response fully processed
}
```

### 14.4 TUI↔Agent Bridge Concurrency Test (NEW Pass 3)

```go
func TestAgentBridge_ConcurrentState(t *testing.T) {
    // Verify atomic.Int32 state reads from TUI footer don't race
    // with concurrent Prompt() calls
    agent := newTestAgent()
    bridge := NewAgentBridge(agent, context.Background())

    var wg sync.WaitGroup
    wg.Add(2)

    // Concurrent agent state reads (simulating footer render)
    go func() {
        defer wg.Done()
        for i := 0; i < 1000; i++ {
            _ = agent.State()  // atomic.Int32 read
        }
    }()

    // Concurrent Prompt calls
    go func() {
        defer wg.Done()
        for i := 0; i < 100; i++ {
            agent.Prompt(context.Background(), "test")
        }
    }()

    wg.Wait()
    // No data race — verified with `go test -race`
}
```

### 14.5 Extension Integration Test (NEW Pass 3)

```go
func TestExtension_Subprocess_Handshake(t *testing.T) {
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()

    // Start an extension manager with one extension
    registry := NewToolRegistry()
    mgr := NewExtensionManager(registry, testExtConfig(t))

    require.NoError(t, mgr.StartAll(ctx))

    // Verify extension tool is registered
    tool, ok := registry.Get("code-review")
    assert.True(t, ok)
    assert.Contains(t, tool.Definition.Name, "code-review")

    // Clean shutdown
    require.NoError(t, mgr.Shutdown(ctx))
}
```

### 14.6 Test Coverage Goals (updated)

| Package | Coverage Goal |
|---------|---------------|
| `xor-llm` types | 100% |
| `xor-llm` provider | 90% via recorded HTTP |
| `xor-agent` core | 90% |
| `xor-agent` tools | 95% |
| `xor-agent` session | 85% |
| **`xor-agent` extension** | **80%** (unit + subprocess integration) |
| `xor-cli` config | 90% |
| **`xor-cli` TUI** | **60%** (model logic, state machines, bridge concurrency) |
| **`xor-cli` profiles** | **90%** (merge, extends, lockfile) |
| **`xor-cli` ship** | **70%** (pipeline orchestration, code gen) |

---

## 15. Development Milestones

**⟵ UPDATED Pass 3:** Phase 10 now includes extension system (12 milestones, ~13 days) plus ship pipeline refinements.

### Phase 1: Foundation (Weeks 1-2)

| Milestone | Deliverable | Dependencies |
|-----------|-------------|--------------|
| 1.1 | Workspace (`go.work` + 4 `go.mod` stubs + `xortest` stub) | None |
| 1.2 | `xor-llm/types.go` — all core types compile | 1.1 |
| 1.3 | `xor-llm/provider.go` — Provider interface + ProviderRegistry (interface) | 1.2 |
| 1.4 | `xor-llm/thinking.go` — ThinkingLevel, ThinkingConfig | 1.2 |
| 1.5 | `xor-llm/model.go` — Model struct, Cost | 1.2 |
| 1.6 | `xor-llm/model_registry.go` — ModelRegistry (interface) + bundled models | 1.5 |
| 1.7 | `xor-llm/anthropic/provider.go` — Anthropic provider (Complete, no streaming) | 1.3, 1.4 |
| 1.8 | `xor-llm/util/uuid.go` — UUID v4 via `crypto/rand` | None |
| 1.9 | `xor-agent/lifecycle.go` — Lifecycle interface + LifecycleGroup | None |
| 1.10 | Tests for all of the above | 1.2-1.9 |

### Phase 2: Agent Loop Core (Weeks 2-3)

| Milestone | Deliverable | Dependencies |
|-----------|-------------|--------------|
| 2.1 | `xor-agent/agent_option.go` — AgentOption type + WithXxx() | Phase 1 |
| 2.2 | `xor-agent/agent.go` — Agent struct + event loop + Prompt() + Shutdown() | 2.1, 1.9 |
| 2.3 | `xor-agent/state.go` — AgentState enum + transitions (atomic.Int32) | 2.2 |
| 2.4 | `xor-agent/system_prompt.go` — SystemPrompt builder | 2.2 |
| 2.5 | `xor-agent/session/store.go` — SessionStore interface + JSONL impl | xor-llm types |
| 2.6 | `xor-agent/session/entry.go` — Entry types | 2.5 |
| 2.7 | Agent integration test (mock provider → mock tools → response) | 2.1-2.6 |
| 2.8 | `xortest/mock_provider.go` — MockProvider + NewEchoProvider() | Phase 1 |

### Phase 3: Tool System + Concurrency Infrastructure (Weeks 3-4)

| Milestone | Deliverable | Dependencies |
|-----------|-------------|--------------|
| 3.1 | `xor-agent/tools/tool.go` — ToolDefinition, AgentTool, ToolResult | xor-llm types |
| 3.2 | `xor-agent/tools/registry.go` — ToolRegistry (interface) + Register/Unregister | 3.1 |
| 3.3 | `xor-agent/tools/truncation.go` — Truncation engine | 3.1 |
| 3.4 | `xor-agent/tools/diff.go` — Edit diff engine | None |
| 3.5 | `xor-agent/tools/worker_pool.go` — Bounded semaphore pool | None |
| 3.6 | `xor-agent/tools/mutation_queue.go` — Per-file serialization | 3.5 |
| 3.7 | `xor-agent/tools/path.go` — Path utilities | None |
| 3.8 | `xor-agent/tools/operations.go` — Operations interfaces + local impls | None |
| 3.9-3.15 | 7 tool implementations (read, write, edit, bash, grep, find, ls) | 3.1, 3.3, 3.8 |
| 3.16 | `xor-agent/tools/toolset.go` — RegisterAllTools(registry, ToolSetConfig) | 3.9-3.15, 3.2 |
| 3.17 | `xor-agent/compaction_watcher.go` — Background compaction goroutine | Phase 2 agent |
| 3.18 | Integration test: agent + tools + session + lifecycle | 3.16, 3.17 |
| 3.19 | `xortest/mock_ops.go` — MockReadOps, MockWriteOps, MockBashOps | Phase 1 |

### Phase 4: CLI — Print Mode (Weeks 4-5)

| Milestone | Deliverable | Dependencies |
|-----------|-------------|--------------|
| 4.1 | `xor-cli/flags.go` — CLIFlags + ParseFlags() | None |
| 4.2 | `xor-cli/config.go` — Config struct + 4-layer LoadConfig() | 4.1, xor-agent Config |
| 4.3 | `xor-cli/build_plan.go` — BuildPlan struct + PlanFromConfig() | 4.2 |
| 4.4 | `xor-cli/config/options_builder.go` — Config → constructor options | 4.3 |
| 4.5 | `xor-cli/modes/print.go` — Print mode | Phase 3, 4.1, 4.2 |
| 4.6 | `xor-cli/main.go` — Entry point (signal-aware, LifecycleGroup) | 4.1-4.5 |
| 4.7 | Wire up real Anthropic API call from CLI | 4.6, Phase 1 |
| 4.8 | End-to-end test: `xor -p "hello"` → response | 4.7 |

### Phase 5: Session + Compaction + Extensions (Weeks 5-6)

| Milestone | Deliverable | Dependencies |
|-----------|-------------|--------------|
| 5.1 | `xor-agent/session/tree.go` — Tree navigation | Phase 2 session |
| 5.2 | `xor-agent/compaction.go` — Compaction trigger + summary | xor-llm thinking |
| 5.3 | Session CLI commands (via flags) | Phase 4 |
| 5.4 | `xor-agent/hooks.go` — Hook types, HookRegistry | Phase 3 |
| 5.5 | `xor-agent/skills/` — Skill struct + SkillLoader | Phase 2 |
| 5.6 | `xor-agent/sandbox/` — LocalProvider + tool routing | Phase 3 tools |
| 5.7 | Extension system: types, protocol, client, goroutines | Phase 4 |
| 5.8 | Extension system: discovery, build, manager, watcher | 5.7 |
| 5.9 | `xor-extension/sdk/` — SDK module (serve, extension, context, result) | Go stdlib |
| 5.10 | Extension integration test | 5.8, 5.9 |

### Phase 6: Profiles + Retry (Weeks 6-7)

| Milestone | Deliverable | Dependencies |
|-----------|-------------|--------------|
| 6.1 | `xor-cli/profiles/profile.go` — Profile struct + deep-merge + extends | Phase 4 config |
| 6.2 | `xor-cli/profiles/loader.go` — Profile discovery (builtin → global → project) | 6.1 |
| 6.3 | `xor-cli/profiles/lock.go` — Extension lockfile | 6.1 |
| 6.4 | `xor-cli/retry.go` — Auto-retry logic | xor-llm ProviderError |
| 6.5 | `xor-cli/message_queue.go` — Steering + follow-up queue | Phase 3 agent |
| 6.6 | Integration test: profile → config → agent wiring | 6.1, 6.2 |

### Phase 7: TUI Basics (Weeks 7-9)

| Step | Deliverable | Dependencies |
|------|-------------|--------------|
| 7.1 | `xor-cli/tui/theme.go` — Theme loading + `StyleFromTheme()` | None |
| 7.2 | `app.go`, `model.go`, `msg.go` — Skeleton top-level model | 7.1 |
| 7.3 | `agent_cmd.go`, `agent_bridge.go` — AgentCmd + OutputBridge | 7.2, Phase 3 agent |
| 7.4 | `editor/editor.go`, `autocomplete.go`, `history.go` — Input editor | 7.2 |
| 7.5 | `messages/message_list.go`, `markdown.go` — Message viewport + glamour | 7.1, 7.2 |
| 7.6 | `view/footer.go` — Footer (model, tokens, cost, state) | 7.2 |
| 7.7 | `view/thinking.go` — Spinner + level-colored border | 7.2 |
| 7.8 | `commands/slash_cmd.go` — /resume, /new, /tree | 7.2 |
| 7.9 | `messages/tool_box.go` — Collapsible tool boxes | 7.1, 7.5 |
| 7.10 | `overlay/session_picker.go` — /resume overlay | 7.2 |
| 7.11 | `view/sidebar.go` — File tree overlay | 7.2 |
| 7.12 | `overlay/help_view.go` — Keybinding help | 7.2 |
| 7.13 | `xor-cli/modes/interactive.go` — Interactive mode entry | 7.1-7.12, Phase 4 |
| 7.14 | End-to-end: `xor` → TUI → type prompt → see response | 7.13 |

### Phase 8: Ship Pipeline Basics (Weeks 8-9)

| Milestone | Deliverable | Dependencies |
|-----------|-------------|--------------|
| 8.1 | `xor-cli/profiles/ship.go` — Ship pipeline (9 steps) | Phase 6 profiles |
| 8.2 | Code generation: main.go + embed files | 8.1 |
| 8.3 | `xor-cli/options.go` — xorcli.Option types | 8.1 |
| 8.4 | `xor ship --profile minimal` working | 8.1-8.3 |
| 8.5 | Extension embedding (`embed_extensions.go`) | Phase 5 extensions |
| 8.6 | Profile baking (`embed_profile.go`) | Phase 6 profiles |
| 8.7 | `xor-cli/self_test.go` — --self-test flag | 8.4 |

### Phase 9: Additional Providers + RPC Mode (Weeks 9-10)

| Milestone | Deliverable | Dependencies |
|-----------|-------------|--------------|
| 9.1 | `xor-llm/openai/provider.go` — OpenAI provider | Phase 1 provider |
| 9.2 | `xor-llm/google/provider.go` — Google Gemini provider | Phase 1 provider |
| 9.3 | `xor-cli/modes/rpc.go` — RPC protocol | Phase 4 |
| 9.4 | `xor-cli/modes/json.go` — JSON lines output | Phase 4 |
| 9.5 | Adopt Cobra for `xor ship` subcommand (9+ flags) | Phase 8 |
| 9.6 | Provider auto-discovery in LoadConfig | 9.1, 9.2 |

### Phase 10: Integration + Polish (Weeks 10-11)

| Milestone | Deliverable | Dependencies |
|-----------|-------------|--------------|
| 10.1 | Full E2E test suite (all modes, providers) | Phases 1-9 |
| 10.2 | Documentation: README, ARCHITECTURE.md, examples | All |
| 10.3 | `CHANGELOG.md` entries for all phases | All |
| 10.4 | GitHub CI pipeline (test, lint, build ship) | All |
| 10.5 | Release automation (`xor ship` → GitHub release) | All |

---

## 16. Review Cross-Reference: What Changed

### 16.1 DI Review (Pass 2) — 10 Issues, All Addressed

Refer to Pass 2 document §13 for full table. Key outcomes: functional options, ops interfaces, LifecycleGroup, interface registries, BuildPlan.

### 16.2 Goroutine Review (Pass 2) — 12 Changes, All Addressed

Refer to Pass 2 document §13 for full table. Key outcomes: event-driven agent loop, compaction watcher, bounded worker pool, atomic.Int32 state, panic recovery, extension lifecycle goroutines.

### 16.3 Library Choices Review (Pass 2) — 4 Corrections

Refer to Pass 2 document §13 for full table. Key outcomes: added `golang.org/x/sync`, `uber-go/multierr`; removed `google/uuid`, `tiktoken-go`; Cobra deferred to Phase 9/10.

### 16.4 TUI Design Review (Pass 3) — 12 Key Changes

| Change | Description | Section |
|--------|-------------|---------|
| TUI package expanded to 18 files | Added app_init.go, model.go, msg.go, constants.go, agent_bridge.go; split editor/, view/, messages/, commands/, overlay/ subdirectories | §10.1 |
| 30 Msg types defined | All agent bridge, editor, queue, overlay, display, theme messages | §4.12 |
| 6 Model types defined | AppModel, EditorModel, MessageListModel, FooterModel, ThinkingIndicator, OverlayManager | §4.13 |
| 3 event flow patterns | Input→Agent, Agent→TUI (streaming), Queue Delivery | §10.3 |
| 22 Pi features mapped | Complete mapping to Bubble Tea patterns with complexity levels | §10.4 |
| Output bridge goroutine | AgentOutputCh → program.Send() safe injection | §10.3, §7 |
| OverlayManager + Overlay interface | Pluggable overlays (session picker, tree, help) | §10.2, §10.5 |
| MessageQueue (steering + followUp) | Queued during streaming, delivered on StateIdle | §10.3, §4.12 |
| Slash command system | /resume, /new, /fork, /tree, /help, etc. | §10.5 |
| Implementation sequence (14 steps) | Detailed per-file milestones for Phase 7 | §10.6 |
| Theme → AppStyles mapping | 51→15 token reduction to lipgloss styles | §10.7 |
| AgentBridge type | tea.Cmd wrappers + OutputBridge goroutine + Cancel | §10.2, §10.7 |

### 16.5 Extension System Review (Pass 3) — 12 Key Changes

| Change | Description | Section |
|--------|-------------|---------|
| Full 12-file package | types, manager, client, protocol, discovery, build, ship, goroutines, watcher, embed | §9.8 |
| 3-tier discovery | Project → User → Ship-embedded with first-match semantics | §9.2 |
| 4 lifecycle goroutines | stdin writer, stdout reader, health monitor, hot-reload watcher | §7, §9.4 |
| Complete JSONL protocol | Method constants, error codes, envelope types, all params/results | §4.6, §9.3 |
| `xor-extension/sdk/` module | Separate zero-dep module, 5 files | §9.6 |
| Context capabilities | Exec(), ReadFile(), WriteFile(), Fetch(), Log(), Progress(), Config() | §4.7, §9.6 |
| ToolRegistry.Unregister() | Added for extension tool lifecycle | §4.3 |
| Extension config from profiles | ProfileExtension type, resolveExtConfig() | §4.11 |
| Crash isolation (4 levels) | Subprocess, context cancel, alive atomic, tool wrapper | §9.5 |
| Ship mode embedding | Code generation for embed_extensions.go | §11.5 |
| Milestone table | 12 items, ~13 days | §9.9 |
| Hot-reload with context cancellation | fsnotify watcher, cancel old ctx, create new ctx+watcher | §9.4 |

### 16.6 Packaging & Ship Review (Pass 3) — 16 Key Changes

| Change | Description | Section |
|--------|-------------|---------|
| 4-layer config precedence | Built-in → Global → Project → CLI flags | §12.3 |
| Directory layout (global + project) | Full ~/.xor/ and .xor/ structures | §12.1-12.2 |
| Config merge semantics | Scalar wins, lists replace, maps deep-merge, null unsets | §12.3 |
| Profile discovery + extends | Builtin→global→project, extends chain per-profile | §13.1-13.2 |
| Composite profiles | `--profile a,b,c` left-to-right merge (extends resolved first) | §13.3 |
| 9-step ship pipeline | Parse→Resolve→Compile→Sandbox→PullImages→Generate→Build→UPX→Cleanup | §11.1 |
| Ship flag reference | --profile, --target, --compress, --no-sandbox, --cache-image, etc. | §11.2 |
| Binary size budget | 15 MB (minimal) → 55-65 MB (sandbox+exts) → 20-30 MB (UPX) | §11.4 |
| Profile baking | Flattened profile embedded; ship binary accepts --profile override | §11.6 |
| `xorcli.Option` types | WithEmbeddedProfile/Extensions/Runsc/Rootfs | §4.14 |
| `--self-test` flag | Verify embedded assets on target machine | §11.8 |
| Extension lockfile | `extensions.lock` for reproducible builds | §13.5 |
| Cobra adoption deferred to Phase 9 | Ship subcommand crosses threshold for Cobra | §5.2 |
| Ship pipeline reuses PlanFromConfig() | Config→options mapping identical between dev and ship | §6 |
| TUI↔Agent bridge concurrency test | atomic.Int32 verification under concurrent access | §14.4 |
| Extension subprocess test | End-to-end subprocess handshake test | §14.5 |

### 16.7 Files Added vs Pass 2 Plan

| New File (Pass 3) | Module | Purpose |
|-------------------|--------|---------|
| `xor-llm/util/uuid.go` | xor-llm | crypto/rand UUID v4 (was Pass 2 §5.4) |
| `xor-agent/extension/types.go` | xor-agent | ExtensionType, ManagedExtension, ExtensionCapabilities |
| `xor-agent/extension/manager.go` | xor-agent | ExtensionManager — lifecycle |
| `xor-agent/extension/client.go` | xor-agent | JSONL Client — sync.Map pending |
| `xor-agent/extension/protocol.go` | xor-agent | Envelope types, method constants, error codes |
| `xor-agent/extension/discovery.go` | xor-agent | 3-tier discovery |
| `xor-agent/extension/build.go` | xor-agent | compile(), CompileError |
| `xor-agent/extension/ship.go` | xor-agent | Ship embedding + code gen |
| `xor-agent/extension/goroutines.go` | xor-agent | 4 lifecycle goroutines |
| `xor-agent/extension/watcher.go` | xor-agent | fsnotify hot reload |
| `xor-agent/extension/embed.go` | xor-agent | Runtime extraction of embedded extensions |
| `xor-extension/go.mod` | xor-extension | SDK module — zero external deps |
| `xor-extension/sdk/serve.go` | xor-extension | SDK Serve() entry point |
| `xor-extension/sdk/extension.go` | xor-extension | Extension, Tool, Hook, Command structs |
| `xor-extension/sdk/context.go` | xor-extension | Context type |
| `xor-extension/sdk/protocol.go` | xor-extension | SDK-side JSONL handling |
| `xor-extension/sdk/result.go` | xor-extension | Result builders |
| `xor-extension/sdk/go.mod` | xor-extension | Zero-dependency module |
| `xor-cli/options.go` | xor-cli | xorcli.Option types for ship embedding |
| `xor-cli/self_test.go` | xor-cli | --self-test flag |
| `xor-cli/tui/app_init.go` | xor-cli | tea.Program creation, config wiring |
| `xor-cli/tui/model.go` | xor-cli | AppModel struct |
| `xor-cli/tui/msg.go` | xor-cli | 30 Msg type definitions |
| `xor-cli/tui/constants.go` | xor-cli | Key constants |
| `xor-cli/tui/agent_bridge.go` | xor-cli | Output bridge goroutine |
| `xor-cli/tui/editor/autocomplete.go` | xor-cli | @-fuzzy + /-command completion |
| `xor-cli/tui/editor/history.go` | xor-cli | Input history ring buffer |
| `xor-cli/tui/editor/shell.go` | xor-cli | !/!! shell execution |
| `xor-cli/tui/editor/image_paste.go` | xor-cli | Ctrl+V image paste (nice-to-have) |
| `xor-cli/tui/view/main_view.go` | xor-cli | Overall layout composition |
| `xor-cli/tui/view/messages.go` | xor-cli | MessageList rendering |
| `xor-cli/tui/view/sidebar.go` | xor-cli | File tree sidebar |
| `xor-cli/tui/messages/message_list.go` | xor-cli | Scrollable message entries |
| `xor-cli/tui/messages/markdown.go` | xor-cli | glamour rendering wrapper |
| `xor-cli/tui/messages/tool_box.go` | xor-cli | Collapsible tool boxes |
| `xor-cli/tui/messages/diff_box.go` | xor-cli | Diff highlight rendering |
| `xor-cli/tui/messages/image_rend.go` | xor-cli | Kitty/iTerm2 image (nice-to-have) |
| `xor-cli/tui/commands/slash_cmd.go` | xor-cli | Slash command dispatch |
| `xor-cli/tui/commands/model_picker.go` | xor-cli | Model cycling |
| `xor-cli/tui/commands/thinking_picker.go` | xor-cli | Thinking level cycling |
| `xor-cli/tui/overlay/session_picker.go` | xor-cli | /resume overlay |
| `xor-cli/tui/overlay/tree_view.go` | xor-cli | /tree overlay |
| `xor-cli/tui/overlay/help_view.go` | xor-cli | Keybinding help |
| `xor-cli/tui/theme.go` | xor-cli | 51→15 token style mapping |
| `xor-cli/profiles/lock.go` | xor-cli | Extension lockfile |
| `xor-cli/tui/agent_cmd_test.go` | xor-cli | TUI↔Agent bridge concurrency test |

**Total new files (Pass 3):** ~48 files added beyond the Pass 2 file listing.
