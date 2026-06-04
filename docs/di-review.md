# DI Review: Revised Dependency Injection Design

> Review of Section 6 ("Dependency Injection Pattern") in `docs/IMPLEMENTATION-PLAN.md`.
> Retains the correct philosophy (no globals, no `init()`, composition root at CLI layer).
> Replaces the ad-hoc wiring with a production-grade DI design using functional options.

---

## 1. Issues Identified in the Current Design

| Issue | Location | Problem |
|-------|----------|---------|
| **Monolithic `AgentOptions` struct** | §6, `NewAgent(provider, AgentOptions)` | All dependencies in one struct → cannot distinguish required vs optional, no partial application, zero discoverability |
| **`NewExtensionManager()` takes no dependencies** | §4.10 | Creates internal `fsnotify.Watcher` and empty map; can't inject a `ToolRegistry` or logger |
| **Tools created via opaque factory** | §6, `CreateCodingTools(cwd, nil)` | No way to inject mock `ReadOps`/`WriteOps`/`BashOps` for testing |
| **No lifecycle management** | §6 wiring example | No `Close()` / `Shutdown()` on Agent, ExtensionManager, or Session — leaking goroutines on every mode switch |
| **`SessionStore` created but never injected** | §6, wiring | Wiring creates `session.NewJSONLStore(...)` but Agent gets a `*Session` directly; the store is an orphan |
| **`Agent` owns concurrency primitives as exported fields** | §4.5, `mu sync.Mutex` | Unexported `mu` is correct in Go, but the concurrency contract is undocumented |
| **`Registry` is concrete, not interface** | §4.1, `type Registry struct` | Implementation detail leaked; impossible to swap for a mock without the interface contract |
| **Config → constructor wiring is manual** | §6 wiring | Every field of `Config` is destructured by hand; error-prone, no clear Config→Options mapper |
| **`SandboxProvider` buried in `AgentOptions`** | §4.5, `Sandbox SandboxProvider` | Sandbox is a tool-execution concern, not an agent concern; should live on `ToolOptions` or be injected into the tool router |
| **No `ExtensionRegistry` type** | §4.10 | Extensions register into `ExtensionManager.extensions` map directly; no typed registry object that can be injected into the Agent |

---

## 2. Revised Constructor Signatures

### 2.1 Core Principle

**Required dependencies as typed parameters. Optional config via functional options.**

```go
// GOOD — required deps are typed params, optional stuff via options
func NewAgent(provider xorllm.Provider, opts ...AgentOption) (*Agent, error)

// BAD — everything in one opaque struct
func NewAgent(provider xorllm.Provider, opts AgentOptions) *Agent
```

### 2.2 Full Signature Set

```go
// ═══════════════════════════════════════════════════════
// xor-llm layer
// ═══════════════════════════════════════════════════════

// Provider interface — unchanged, correct
type Provider interface {
    Name() string
    Complete(ctx context.Context, req *Request) (*Response, error)
    CompleteStream(ctx context.Context, req *Request) (<-chan StreamEvent, error)
    Models() ([]Model, error)
}

// ProviderRegistry — interface for testability
type ProviderRegistry interface {
    Register(p Provider) error
    Get(name string) (Provider, error)
    Providers() map[string]Provider
    ListModels() ([]Model, error)
}

// NewProviderRegistry — takes optional initial providers
func NewProviderRegistry(providers ...Provider) ProviderRegistry

// ModelRegistry — interface (same rationale)
type ModelRegistry interface {
    Register(model Model) error
    Find(provider, id string) (*Model, error)
    List() []Model
    ListByProvider(provider string) []Model
    Resolve(pattern string) (*Model, error)
}

func NewModelRegistry(models ...Model) ModelRegistry

// Provider constructors — Config injected directly, fine as-is
func NewAnthropicProvider(cfg AnthropicConfig) *AnthropicProvider
func NewOpenAIProvider(cfg OpenAIConfig) *OpenAIProvider
func NewGoogleProvider(cfg GoogleConfig) *GoogleProvider
```

```go
// ═══════════════════════════════════════════════════════
// xor-agent layer
// ═══════════════════════════════════════════════════════

// Agent — required: provider | options: model, tools, session, hooks, etc.
func NewAgent(provider xorllm.Provider, opts ...AgentOption) (*Agent, error)

// AgentOption — functional options
type AgentOption func(*agentConfig) error

type agentConfig struct {
    model       xorllm.Model
    tools       ToolRegistry          // not []AgentTool
    session     *Session
    sessionStore SessionStore          // for auto-save during agent run
    hooks       *Hooks
    systemPrompt *SystemPrompt
    thinking    xorllm.ThinkingLevel
    maxTokens   int
    temperature float64
    logger      Logger                // optional logger interface
}

func WithModel(m xorllm.Model) AgentOption { ... }
func WithTools(tr ToolRegistry) AgentOption { ... }
func WithSession(sess *Session, store SessionStore) AgentOption { ... }
func WithHooks(h *Hooks) AgentOption { ... }
func WithSystemPrompt(sp *SystemPrompt) AgentOption { ... }
func WithThinking(level xorllm.ThinkingLevel) AgentOption { ... }
func WithMaxTokens(n int) AgentOption { ... }
func WithTemperature(f float64) AgentOption { ... }
func WithLogger(l Logger) AgentOption { ... }
```

```go
// ToolRegistry — injected into Agent and ExtensionManager
type ToolRegistry interface {
    Register(def ToolDefinition) error
    Get(name string) (AgentTool, bool)
    GetAll() []AgentTool
}

func NewToolRegistry() ToolRegistry

// Individual tool constructors — operations interfaces injected
func NewReadTool(ops ReadOperations, opts ...ReadToolOption) *ToolDefinition
func NewWriteTool(ops WriteOperations, opts ...WriteToolOption) *ToolDefinition
func NewEditTool(ops EditOperations, opts ...EditToolOption) *ToolDefinition
func NewBashTool(ops BashOperations, opts ...BashToolOption) *ToolDefinition
func NewGrepTool(ops GrepOperations) *ToolDefinition
func NewFindTool(ops FindOperations) *ToolDefinition
func NewLsTool(ops LsOperations) *ToolDefinition

// ToolSets — convenience builders (still explicit, but accept ops)
type ToolSetConfig struct {
    Cwd     string
    ReadOps  ReadOperations
    WriteOps WriteOperations
    EditOps  EditOperations
    BashOps  BashOperations
    GrepOps  GrepOperations
    FindOps  FindOperations
    LsOps    LsOperations

    AllowBash  bool
    Sandbox    SandboxProvider   // nil = local
}

func RegisterAllTools(registry ToolRegistry, cfg ToolSetConfig) error
```

```go
// ExtensionManager — dependencies injected
type ExtensionManager struct { /* unexported */ }

func NewExtensionManager(registry ToolRegistry, extCfg ExtensionConfig, opts ...ExtensionOption) (*ExtensionManager, error)

type ExtensionConfig struct {
    ExtensionsDir string
    CacheDir      string
}

type ExtensionOption func(*extManagerConfig) error

func WithWatcher(w *fsnotify.Watcher) ExtensionOption { ... }
func WithLogger(l Logger) ExtensionOption { ... }

func (m *ExtensionManager) Load(name string) error
func (m *ExtensionManager) StartAll(ctx context.Context) error
func (m *ExtensionManager) StopAll(ctx context.Context) error
func (m *ExtensionManager) Shutdown(ctx context.Context) error
```

```go
// SessionStore — interface (already defined in plan, correct)
type SessionStore interface {
    Create(cwd string) (*Session, error)
    Open(path string) (*Session, error)
    Save(session *Session) error
    List(cwd string) ([]SessionID, error)
    ContinueRecent(cwd string) (*Session, error)
    Close() error          // ADD: lifecycle
}

func NewJSONLStore(dir string) *JSONLStore  // returns concrete, but satisfies SessionStore
```

```go
// Hooks — collection, injected via option
type Hooks struct {
    BeforeTool []func(ctx context.Context, td *ToolDefinition) error
    AfterLLMCall []func(ctx context.Context, req *Request, resp *Response) error
    OnError []func(ctx context.Context, err error) error
}

type HookRegistry interface {
    RegisterBeforeTool(f func(ctx context.Context, td *ToolDefinition) error)
    RegisterAfterLLMCall(f func(ctx context.Context, req *Request, resp *Response) error)
    RegisterOnError(f func(ctx context.Context, err error) error)
    Compile() *Hooks
}

func NewHookRegistry() HookRegistry
```

```go
// ═══════════════════════════════════════════════════════
// xor-cli layer
// ═══════════════════════════════════════════════════════

// Config → construction options
// Config is loaded by ConfigLoader; converted into constructor params by factory

type ConfigLoader interface {
    Load(cwd string, flags *CLIFlags) (*Config, error)
}

type ConfigLoader struct{}
func NewConfigLoader() *ConfigLoader   // no deps = fine

// ConfigToOptions — converts Config + flags into function options
// Don't pass Config{} around; convert it into the specific
// option types each constructor needs.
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

---

## 3. Lifecycle-Aware `io.Closer` Contracts

Every component that owns resources implements `Shutdown(ctx) error`:

```go
type Shutdowner interface {
    Shutdown(ctx context.Context) error
}

// Agent lifecycle
func (a *Agent) Shutdown(ctx context.Context) error {
    // 1. Cancel in-flight LLM call
    // 2. Wait for tool pool drain
    // 3. Save session (if sessionStore provided)
    // 4. Close session store handle
}

// ExtensionManager lifecycle
func (m *ExtensionManager) Shutdown(ctx context.Context) error {
    // 1. SIGTERM each subprocess
    // 2. Wait for graceful exit
    // 3. SIGKILL stragglers after timeout
    // 4. Close watcher
}

// JSONLStore lifecycle
func (s *JSONLStore) Shutdown(ctx context.Context) error {
    // Flush any buffered writes
    // Close file handles
}
```

The composition root (`main.go`) guarantees:

```go
func run(ctx context.Context) (err error) {
    // Build
    buildPlan, _ := PlanFromConfig(cfg, flags)
    agent, _ := wireAgent(ctx, buildPlan)
    extMan, _ := wireExtensions(ctx, buildPlan)

    // Deferred shutdown in reverse dependency order
    defer extMan.Shutdown(ctx)
    defer agent.Shutdown(ctx)

    // Run mode
    return dispatchMode(ctx, flags, agent)
}
```

---

## 4. Full Wiring for Each Operation Mode

### 4.1 Print Mode (`xor -p "hello"`)

```go
func runPrint(ctx context.Context, flags *CLIFlags) error {
    // === Phase 1: Config loading (no deps) ===
    cfg, err := config.NewLoader().Load(getCwd(flags), flags)
    if err != nil { return fmt.Errorf("config: %w", err) }

    // === Phase 2: Build plan ===
    plan, err := PlanFromConfig(cfg, flags)
    if err != nil { return fmt.Errorf("plan: %w", err) }

    // === Phase 3: Provider layer ===
    provider := buildProvider(cfg, plan.ProviderOpts...)

    // === Phase 4: Model resolution ===
    modelReg := xorllm.NewModelRegistry(bundledModels...)
    model, err := modelReg.Resolve(cfg.Model)
    if err != nil { return fmt.Errorf("model %s: %w", cfg.Model, err) }

    // === Phase 5: Tool layer ===
    toolReg := xoragent.NewToolRegistry()
    if err := RegisterAllTools(toolReg, plan.ToolOpts); err != nil {
        return fmt.Errorf("tools: %w", err)
    }

    // === Phase 6: Session layer ===
    var sess *xoragent.Session
    var store xoragent.SessionStore
    if !flags.NoSession {
        store = session.NewJSONLStore(cfg.Session.Dir)
        sess, err = resolveSession(store, flags, getCwd(flags))
        if err != nil { return fmt.Errorf("session: %w", err) }
    }

    // === Phase 7: Agent ===
    agent, err := xoragent.NewAgent(provider,
        xoragent.WithModel(*model),
        xoragent.WithTools(toolReg),
        xoragent.WithSession(sess, store),
        xoragent.WithThinking(resolveThinkingLevel(cfg.Thinking)),
        xoragent.WithMaxTokens(cfg.Agent.MaxTokens),
        xoragent.WithTemperature(cfg.Agent.Temperature),
    )
    if err != nil { return fmt.Errorf("agent: %w", err) }
    defer agent.Shutdown(ctx)

    // === Phase 8: Dispatch ===
    prompt := strings.Join(flags.Messages, " ")
    resp, err := agent.Prompt(ctx, prompt)
    if err != nil { return fmt.Errorf("prompt: %w", err) }

    return renderResponse(os.Stdout, resp)
}
```

### 4.2 Interactive Mode (`xor` — starts TUI)

```go
func runInteractive(ctx context.Context, flags *CLIFlags) error {
    cfg, _ := config.NewLoader().Load(getCwd(flags), flags)
    plan, _ := PlanFromConfig(cfg, flags)

    provider := buildProvider(cfg, plan.ProviderOpts...)
    modelReg := xorllm.NewModelRegistry(bundledModels...)
    model, _ := modelReg.Resolve(cfg.Model)

    // Tools — sandbox injected via ToolSetConfig
    toolReg := xoragent.NewToolRegistry()
    RegisterAllTools(toolReg, plan.ToolOpts)

    // Extensions — injected with same ToolRegistry
    extMan, _ := extension.NewExtensionManager(toolReg,
        extension.ExtConfig{ExtensionsDir: getExtensionsDir(cfg)},
        extension.WithLogger(log.Default()),
    )
    extMan.StartAll(ctx)
    defer extMan.Shutdown(ctx)

    // Session
    store := session.NewJSONLStore(cfg.Session.Dir)
    sess, _ := resolveSession(store, flags, getCwd(flags))

    // Agent — same pattern, different options
    agent, _ := xoragent.NewAgent(provider,
        xoragent.WithModel(*model),
        xoragent.WithTools(toolReg),
        xoragent.WithSession(sess, store),
        xoragent.WithThinking(resolveThinkingLevel(cfg.Thinking)),
        xoragent.WithLogger(log.Default()),
        xoragent.WithTemperature(cfg.Agent.Temperature),
    )
    defer agent.Shutdown(ctx)

    // Theme
    theme, _ := loadTheme(cfg.Theme)

    // TUI model — agent + theme injected
    tuiModel := tui.NewModel(agent, theme,
        tui.WithFooterVisible(true),
        tui.WithThinkingIndicator(true),
    )

    prog := tea.NewProgram(tuiModel, tea.WithAltScreen())
    return prog.Run()
}
```

### 4.3 SDK Mode (embedded agent in user code)

This is the most important test: does the DI design let a library user wire it up in 10 lines?

```go
package main

import (
    "context"
    "fmt"
    "os"

    xoragent "github.com/earendil-works/xor/xor-agent"
    "github.com/earendil-works/xor/xor-agent/session"
    "github.com/earendil-works/xor/xor-agent/tools"
    xorllm "github.com/earendil-works/xor/xor-llm"
    "github.com/earendil-works/xor/xor-llm/anthropic"
)

func main() {
    ctx := context.Background()

    // 1. Provider
    provider := anthropic.NewProvider(anthropic.Config{
        APIKey: os.Getenv("ANTHROPIC_API_KEY"),
    })

    // 2. Tools
    reg := xoragent.NewToolRegistry()
    reg.Register(*tools.NewReadTool(tools.LocalReadOps{}))
    reg.Register(*tools.NewBashTool(tools.LocalBashOps{},
        tools.WithAllowedCommands([]string{"ls", "cat", "pwd"}),
    ))

    // 3. Session (optional)
    store := session.NewJSONLStore("./.xor-sessions")
    sess, _ := store.Create("/home/user/project")

    // 4. Agent
    agent, err := xoragent.NewAgent(provider,
        xoragent.WithModel(xorllm.Model{ID: "claude-sonnet-4-20250514"}),
        xoragent.WithTools(reg),
        xoragent.WithSession(sess, store),
    )
    if err != nil { panic(err) }
    defer agent.Shutdown(ctx)

    // 5. Use
    resp, _ := agent.Prompt(ctx, "What files are in this directory?")
    fmt.Println(resp.Content[0].Text)
}
```

---

## 5. Testing Patterns

### 5.1 Mock Provider

```go
// xortest/mock_provider.go — in xor-llm, exported as test helper
type MockProvider struct {
    NameFn           func() string
    CompleteFn       func(context.Context, *xorllm.Request) (*xorllm.Response, error)
    CompleteStreamFn func(context.Context, *xorllm.Request) (<-chan xorllm.StreamEvent, error)
    ModelsFn         func() ([]xorllm.Model, error)
}

func (m *MockProvider) Name() string                                    { return m.NameFn() }
func (m *MockProvider) Complete(ctx context.Context, r *xorllm.Request) (*xorllm.Response, error) { return m.CompleteFn(ctx, r) }
func (m *MockProvider) CompleteStream(ctx context.Context, r *xorllm.Request) (<-chan xorllm.StreamEvent, error) { return m.CompleteStreamFn(ctx, r) }
func (m *MockProvider) Models() ([]xorllm.Model, error)                { return m.ModelsFn() }

// Quick builder for common test scenarios
func NewEchoProvider() *MockProvider {
    return &MockProvider{
        CompleteFn: func(_ context.Context, req *xorllm.Request) (*xorllm.Response, error) {
            text := "No response"
            if len(req.Messages) > 0 {
                text = req.Messages[0].Content[0].Text
            }
            return &xorllm.Response{Content: []xorllm.ContentBlock{{Type: xorllm.ContentText, Text: text}}}, nil
        },
        CompleteStreamFn: func(_ context.Context, req *xorllm.Request) (<-chan xorllm.StreamEvent, error) {
            ch := make(chan xorllm.StreamEvent, 2)
            ch <- xorllm.StreamEvent{Type: "text", Content: xorllm.ContentBlock{Text: "echo"}}
            ch <- xorllm.StreamEvent{Type: "done"}
            return ch, nil
        },
    }
}
```

### 5.2 Mock Tool Operations

```go
// xortest/mock_ops.go
type MockReadOps struct {
    ReadFileFn func(string) ([]byte, error)
    AccessFn   func(string) error
}

func (m *MockReadOps) ReadFile(p string) ([]byte, error) { return m.ReadFileFn(p) }
func (m *MockReadOps) Access(p string) error             { return m.AccessFn(p) }

// Combined: inject mock ops, get deterministic tool behavior
func TestAgentWithTools(t *testing.T) {
    readOps := &MockReadOps{
        ReadFileFn: func(p string) ([]byte, error) { return []byte("mock content"), nil },
    }
    reg := xoragent.NewToolRegistry()
    reg.Register(*tools.NewReadTool(readOps))
    reg.Register(*tools.NewWriteTool(&MockWriteOps{...}))

    agent, _ := xoragent.NewAgent(NewEchoProvider(),
        xoragent.WithTools(reg),
    )
    // ... use agent
}
```

### 5.3 Agent Integration Test (full wiring)

```go
func TestAgentFullPrompt(t *testing.T) {
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()

    dir := t.TempDir()
    store := session.NewJSONLStore(dir)
    sess, _ := store.Create(dir)

    reg := xoragent.NewToolRegistry()
    reg.Register(*tools.NewReadTool(tools.LocalReadOps{}))
    reg.Register(*tools.NewLsTool(tools.LocalLsOps{}))

    agent, _ := xoragent.NewAgent(NewEchoProvider(),
        xoragent.WithTools(reg),
        xoragent.WithSession(sess, store),
    )
    defer agent.Shutdown(ctx)

    resp, err := agent.Prompt(ctx, "hello")
    assert.NoError(t, err)
    assert.Equal(t, "hello", resp.Content[0].Text)
}
```

---

## 6. Config → Options Mapping Strategy

Instead of wiring code that destructures `Config` fields manually (error-prone, repetitive), define a builder that converts the loaded config into constructor options:

```go
// In xor-cli/config/options.go

type ConfigOptionsBuilder struct {
    cfg    *Config
    flags  *CLIFlags
    cwd    string
    errors []error
}

func NewConfigOptionsBuilder(cfg *Config, flags *CLIFlags, cwd string) *ConfigOptionsBuilder {
    return &ConfigOptionsBuilder{cfg: cfg, flags: flags, cwd: cwd}
}

func (b *ConfigOptionsBuilder) Build() (*BuildPlan, error) {
    plan := &BuildPlan{}
    // ... populate from cfg + flags
    return plan, errors.Join(b.errors...)
}

// ── or simpler: top-level functions ──

func AgentOptionsFromConfig(cfg *Config, flags *CLIFlags, deps AgentDeps) []AgentOption {
    var opts []AgentOption
    if deps.Model != nil { opts = append(opts, WithModel(*deps.Model)) }
    if deps.Tools != nil { opts = append(opts, WithTools(deps.Tools)) }
    if deps.Session != nil { opts = append(opts, WithSession(deps.Session, deps.Store)) }
    // ...
    return opts
}
```

**Principle**: the wiring functions are simple, flat, and completely explicit. No reflection, no struct tags, no hidden magic. Every dependency is visible in a 50-line `main()`.

---

## 7. Comparison: Before vs After

| Aspect | Current Plan (§6) | Revised Design |
|--------|------------------|----------------|
| **Agent constructor** | `NewAgent(provider, AgentOptions)` | `NewAgent(provider, ...AgentOption)` |
| **Tool wiring** | `CreateCodingTools(cwd, nil)` — opaque | `RegisterAllTools(registry, ToolSetConfig)` — explicit ops injection |
| **Extension manager** | `NewExtensionManager()` — no deps | `NewExtensionManager(toolRegistry, extConfig)` — typed |
| **Lifecycle** | None | `Shutdown(ctx)` on Agent, ExtensionManager, SessionStore |
| **Registry type** | Concrete struct | Interface (`ProviderRegistry`, `ModelRegistry`, `ToolRegistry`) |
| **Session store** | Orphan in wiring | Injected into Agent via `WithSession(sess, store)` |
| **Config → wiring** | Manual destructuring in `run()` | `PlanFromConfig()` or `AgentOptionsFromConfig()` |
| **Testability** | "Mock provider" described | Full mock suite: `MockProvider`, `MockReadOps`, tools with injectable ops |
| **SDK use** | Not shown | 10-line `main()` demo for embedded use |
| **Error handling** | `agent, _ := ...` (ignored errors) | `*Agent, error` return from every constructor |
