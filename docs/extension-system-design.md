# Extension System: Detailed Implementation Design

> **Based on:** Merged Implementation Plan (`docs/IMPLEMENTATION-PLAN.md`) §4.11, §7, §9, §10, §13
> **Status:** Pass 3 design — ready for implementation in Phase 10 (Weeks 9-10)

---

## 1. Type Definitions — `xor-agent/extension/`

### 1.1 Core Types (`types.go`)

```go
package extension

import (
    "context"
    "os/exec"
    "sync"
    "sync/atomic"

    "github.com/earendil-works/xor/xor-agent/tools"
    "github.com/fsnotify/fsnotify"
)

// ExtensionType enumerates the five extension kinds.
type ExtensionType string

const (
    ExtTypeTool    ExtensionType = "tool"     // Registers tools in ToolRegistry
    ExtTypeHook    ExtensionType = "hook"     // Hooks into agent lifecycle events
    ExtTypeCommand ExtensionType = "command"  // Registers /-prefixed slash commands
    ExtTypeRender  ExtensionType = "render"   // Custom TUI message rendering
    ExtTypeSandbox ExtensionType = "sandbox"  // Sandbox provider
)

// ExtensionKind maps extension types to their resource registration targets.
// Each extension can declare multiple capabilities (tools, hooks, etc.).
type ExtensionCapabilities struct {
    Tools           []ToolRegistration    `json:"tools,omitempty"`
    Hooks           []string              `json:"hooks,omitempty"`           // event names
    Commands        []string              `json:"commands,omitempty"`        // /command names
    RenderTopics    []string              `json:"render_topics,omitempty"`   // message type topics
    SandboxProfiles []string              `json:"sandbox_profiles,omitempty"`
}

// ManagedExtension tracks one running extension instance.
type ManagedExtension struct {
    Name    string            // directory name in extensions path
    Type    ExtensionType     // primary type
    Source  string            // path to extension source directory
    Binary  string            // path to compiled binary (cache)
    Cmd     *exec.Cmd         // running subprocess handle (nil when stopped)
    Client  *Client           // JSONL client for this subprocess
    Caps    ExtensionCapabilities // declared capabilities from handshake

    // Internal lifecycle state
    inputCh    chan []byte          // stdin writer consumes from this
    responseCh chan *Response       // stdout reader dispatches here
    readyCh    chan struct{}        // closed after handshake completes
    alive      atomic.Bool         // true when subprocess is healthy
    ctx        context.Context      // lifecycle context (cancelled on stop/reload)
    cancel     context.CancelFunc   // cancels ctx
    mu         sync.Mutex           // protects state transitions
}

// ExtensionState represents the observable lifecycle phase.
type ExtensionState int32 // atomic

const (
    StateUnknown  ExtensionState = 0
    StateLoading  ExtensionState = 1
    StateRunning  ExtensionState = 2
    StateStopping ExtensionState = 3
    StateStopped  ExtensionState = 4
    StateError    ExtensionState = 5
)
```

### 1.2 ExtensionManager (`manager.go`)

```go
// ExtensionManager is the central controller for all extensions.
// It is a Lifecycle component (StartAll, Shutdown, etc.).
type ExtensionManager struct {
    registry   ToolRegistry                // injected — extensions register tools here
    extensions map[string]*ManagedExtension
    config     ExtensionConfig
    rootCtx    context.Context
    mu         sync.RWMutex
    state      atomic.Int32 // ExtensionState

    // Discovery caches (lazily populated)
    sourceDirs  []string                  // ordered search paths
    discoverMu  sync.Mutex
    discovered  map[string]DiscoveredExt  // name → discovered metadata
}

// ExtensionConfig — configuration for extension discovery and lifecycle.
type ExtensionConfig struct {
    // ExtensionsDir is the primary search root (default ~/.xor/extensions/).
    ExtensionsDir string

    // ProjectDir is secondary; xor looks for .xor/extensions/ inside it.
    ProjectDir string

    // ShipExtensions lists extension names to embed in ship mode.
    // These are compiled binaries in CacheDir/ship/<name>.
    ShipExtensions []string

    // CacheDir is where compiled extension binaries live (default ~/.xor/cache/ext/).
    CacheDir string

    // WatchExtensions enables hot-reload via fsnotify (default true for dev mode).
    WatchExtensions bool

    // DevMode enables auto-recompile on source changes.
    DevMode bool
}

// defaultConfig returns sensible defaults.
func defaultConfig() ExtensionConfig {
    home, _ := os.UserHomeDir()
    return ExtensionConfig{
        ExtensionsDir:   filepath.Join(home, ".xor", "extensions"),
        CacheDir:        filepath.Join(home, ".xor", "cache", "extensions"),
        WatchExtensions: true,
        DevMode:         true,
    }
}

// ExtensionOption is a functional option for NewExtensionManager.
type ExtensionOption func(*extConfig) error

func WithExtensionsDir(dir string) ExtensionOption { ... }
func WithProjectDir(dir string) ExtensionOption { ... }
func WithCacheDir(dir string) ExtensionOption { ... }
func WithShipExtensions(names []string) ExtensionOption { ... }
func WithDevMode(enabled bool) ExtensionOption { ... }
func WithWatcher(w *fsnotify.Watcher) ExtensionOption { ... }
func WithLogger(l Logger) ExtensionOption { ... }

// NewExtensionManager creates the manager.
// Required: registry (must be non-nil). Config defaults if zero-valued.
func NewExtensionManager(registry ToolRegistry, cfg ExtensionConfig, opts ...ExtensionOption) (*ExtensionManager, error) {
    if registry == nil {
        return nil, errors.New("extension: ToolRegistry is required")
    }
    // Apply defaults, then functional options...
    // Initialize extensions map, discovery cache, etc.
}

// Lifecycle methods:

// StartAll builds (if dev mode) and starts every discovered extension.
func (m *ExtensionManager) StartAll(ctx context.Context) error { ... }

// Shutdown stops all extensions gracefully with a deadline.
func (m *ExtensionManager) Shutdown(ctx context.Context) error {
    var g errgroup.Group
    m.mu.RLock()
    names := make([]string, 0, len(m.extensions))
    for name := range m.extensions {
        names = append(names, name)
    }
    m.mu.RUnlock()

    for _, name := range names {
        name := name
        g.Go(func() error {
            return m.Stop(ctx, name)
        })
    }
    return g.Wait()
}

// Per-extension lifecycle:

// Load discovers an extension and compiles if needed. Does not start.
func (m *ExtensionManager) Load(name string) error {
    ext, err := m.discover(name)
    if err != nil { return err }

    if m.config.DevMode {
        if err := m.compile(ext); err != nil { return err }
    }

    m.mu.Lock()
    m.extensions[name] = ext
    m.mu.Unlock()
    return nil
}

// Start launches the subprocess, performs handshake, registers capabilities.
func (m *ExtensionManager) Start(ctx context.Context, name string) error {
    m.mu.RLock()
    ext, ok := m.extensions[name]
    m.mu.RUnlock()
    if !ok { return fmt.Errorf("extension %q not loaded", name) }

    ext.mu.Lock()
    defer ext.mu.Unlock()

    ctx, cancel := context.WithCancel(m.rootCtx)
    ext.ctx = ctx
    ext.cancel = cancel

    // 1. exec.Command
    cmd := exec.CommandContext(ctx, ext.Binary)
    ext.Cmd = cmd

    // 2. Wire stdin/stdout pipes
    stdin, err := cmd.StdinPipe()
    if err != nil { return err }
    stdout, err := cmd.StdoutPipe()
    if err != nil { return err }
    stderr, err := cmd.StderrPipe()
    if err != nil { return err }

    // 3. Start subprocess
    if err := cmd.Start(); err != nil { return err }
    ext.alive.Store(true)

    // 4. Launch 3 lifecycle goroutines
    inputCh := make(chan []byte, 32)
    responseCh := make(chan *Response, 32)
    ext.inputCh = inputCh
    ext.responseCh = responseCh

    GoRecovered(ctx, "ext:stdin", func() error {
        return writeStdinLoop(ctx, stdin, inputCh)
    })
    GoRecovered(ctx, "ext:stdout", func() error {
        return readStdoutLoop(ctx, stdout, responseCh, ext.Client)
    })
    GoRecovered(ctx, "ext:health", func() error {
        return healthMonitor(ctx, stderr, &ext.alive)
    })

    // 5. Handshake
    caps, err := ext.Client.Call(ctx, "initialize", map[string]any{
        "protocolVersion": ProtocolVersion,
        "config":          m.resolveExtConfig(name),
    })
    if err != nil { return fmt.Errorf("handshake failed: %w", err) }
    ext.Caps = caps

    // 6. Register tools/hooks/commands in the agent's registries
    m.registerCapabilities(ctx, ext)

    close(ext.readyCh)
    return nil
}

// Stop sends shutdown, kills subprocess, unregisters capabilities.
func (m *ExtensionManager) Stop(ctx context.Context, name string) error {
    m.mu.RLock()
    ext, ok := m.extensions[name]
    m.mu.RUnlock()
    if !ok { return nil }

    ext.mu.Lock()
    defer ext.mu.Unlock()

    if !ext.alive.Load() {
        return nil
    }

    // 1. Unregister capabilities
    m.unregisterCapabilities(ctx, ext)

    // 2. Send shutdown via JSONL
    _, _ = ext.Client.Call(ctx, "shutdown", nil)

    // 3. Cancel context → goroutines exit
    ext.cancel()

    // 4. Grace period, then SIGKILL
    done := make(chan struct{}, 1)
    go func() {
        ext.Cmd.Wait()
        close(done)
    }()
    select {
    case <-done:
    case <-time.After(1 * time.Second):
        ext.Cmd.Process.Signal(syscall.SIGKILL)
    }

    ext.alive.Store(false)
    ext.Cmd = nil
    return nil
}

// Reload stops, recompiles, restarts, and re-registers.
func (m *ExtensionManager) Reload(ctx context.Context, name string) error {
    if err := m.Stop(ctx, name); err != nil {
        return fmt.Errorf("stop failed: %w", err)
    }
    // Recompile
    if m.config.DevMode {
        if err := m.compileByName(name); err != nil {
            return fmt.Errorf("recompile failed: %w", err)
        }
    }
    // Restart
    return m.Start(ctx, name)
}

// List returns snapshots of all managed extensions.
func (m *ExtensionManager) List() []ManagedExtension { ... }
```

---

## 2. Extension Discovery — `xor-agent/extension/discovery.go`

### Search Order

Extensions are discovered in this order (first match wins):

```
1. Project-local:   <project>/.xor/extensions/<name>/main.go
2. User-wide:       ~/.xor/extensions/<name>/main.go
3. Ship-embedded:   //go:embed (compiled binary in binary's data)
```

### Discovery Algorithm

```go
// DiscoveredExt is the metadata discovered before compilation.
type DiscoveredExt struct {
    Name           string
    Type           ExtensionType     // inferred from manifest or default "tool"
    SourceDir      string            // path to extension Go module
    BinaryPath     string            // path to compiled binary (after build)
    ShipEmbedded   bool              // true if compiled into xor binary
    ManifestPath   string            // optional xor.yaml in extension dir
}

// Discover returns metadata for all discoverable extensions.
func (m *ExtensionManager) Discover() ([]DiscoveredExt, error) {
    m.discoverMu.Lock()
    defer m.discoverMu.Unlock()

    var results []DiscoveredExt

    // Priority 1: project-local .xor/extensions/
    if m.config.ProjectDir != "" {
        projExt := filepath.Join(m.config.ProjectDir, ".xor", "extensions")
        if entries, err := os.ReadDir(projExt); err == nil {
            for _, e := range entries {
                if e.IsDir() && isValidExtDir(filepath.Join(projExt, e.Name())) {
                    results = append(results, DiscoveredExt{
                        Name:       e.Name(),
                        Type:       inferType(filepath.Join(projExt, e.Name())),
                        SourceDir:  filepath.Join(projExt, e.Name()),
                        BinaryPath: binaryPath(m.config.CacheDir, e.Name()),
                    })
                }
            }
        }
    }

    // Priority 2: user-wide ~/.xor/extensions/
    if entries, err := os.ReadDir(m.config.ExtensionsDir); err == nil {
        for _, e := range entries {
            if e.IsDir() && isValidExtDir(filepath.Join(m.config.ExtensionsDir, e.Name())) {
                // Skip if name already found project-locally
                if alreadyFound(results, e.Name()) {
                    continue
                }
                results = append(results, DiscoveredExt{
                    Name:       e.Name(),
                    Type:       inferType(filepath.Join(m.config.ExtensionsDir, e.Name())),
                    SourceDir:  filepath.Join(m.config.ExtensionsDir, e.Name()),
                    BinaryPath: binaryPath(m.config.CacheDir, e.Name()),
                })
            }
        }
    }

    // Priority 3: ship-embedded (only in ship mode)
    for _, name := range m.config.ShipExtensions {
        if alreadyFound(results, name) {
            continue
        }
        binaryData, ok := embeddedExtensions[name]
        if !ok {
            continue
        }
        // Write embedded binary to cache, make executable
        binPath := binaryPath(m.config.CacheDir, name)
        os.MkdirAll(filepath.Dir(binPath), 0755)
        os.WriteFile(binPath, binaryData, 0755)

        results = append(results, DiscoveredExt{
            Name:         name,
            Type:         ExtTypeTool, // default; manifest may override
            BinaryPath:   binPath,
            ShipEmbedded: true,
        })
    }

    return results, nil
}

// Helper: isValidExtDir checks for main.go or xor.yaml.
func isValidExtDir(dir string) bool {
    if _, err := os.Stat(filepath.Join(dir, "main.go")); err == nil {
        return true
    }
    if _, err := os.Stat(filepath.Join(dir, "xor.yaml")); err == nil {
        return true
    }
    return false
}

// Helper: inferType reads xor.yaml or defaults to "tool".
func inferType(dir string) ExtensionType {
    data, err := os.ReadFile(filepath.Join(dir, "xor.yaml"))
    if err != nil {
        return ExtTypeTool // default
    }
    var manifest struct {
        Type ExtensionType `yaml:"type"`
    }
    if yaml.Unmarshal(data, &manifest); manifest.Type != "" {
        return manifest.Type
    }
    return ExtTypeTool
}
```

---

## 3. Subprocess Lifecycle — 3 Goroutines

### 3.1 Stdin Writer Goroutine

```go
func writeStdinLoop(ctx context.Context, w io.WriteCloser, inputCh <-chan []byte) error {
    defer w.Close()
    enc := json.NewEncoder(w)
    for {
        select {
        case <-ctx.Done():
            return ctx.Err()
        case msg := <-inputCh:
            if err := enc.Encode(json.RawMessage(msg)); err != nil {
                return fmt.Errorf("stdin write: %w", err)
            }
        }
    }
}
```

### 3.2 Stdout Reader Goroutine

```go
func readStdoutLoop(ctx context.Context, r io.ReadCloser, responseCh chan<- *Response, client *Client) error {
    defer r.Close()
    dec := json.NewDecoder(r)
    for {
        var raw json.RawMessage
        if err := dec.Decode(&raw); err != nil {
            if errors.Is(err, io.EOF) || errors.Is(err, os.ErrClosed) {
                return nil
            }
            return fmt.Errorf("stdout decode: %w", err)
        }

        // Parse the envelope to get id
        var envelope struct {
            ID string `json:"id"`
        }
        if err := json.Unmarshal(raw, &envelope); err != nil {
            continue // skip malformed
        }

        // Dispatch to pending call via Client
        if client != nil {
            client.dispatch(envelope.ID, raw)
        }
    }
}
```

### 3.3 Health Monitor Goroutine

```go
func healthMonitor(ctx context.Context, stderr io.ReadCloser, alive *atomic.Bool) error {
    defer stderr.Close()
    scanner := bufio.NewScanner(io.LimitReader(stderr, 10<<10)) // cap at 10KB
    for scanner.Scan() {
        line := scanner.Text()
        fmt.Fprintf(os.Stderr, "[ext:stderr] %s\n", line)
    }
    // If stderr closes, the process may have exited
    alive.Store(false)
    return scanner.Err()
}
```

### 3.4 Lifecycle Diagram

```
                    ╔══════════════════════════╗
                    ║   ExtensionManager       ║
                    ║   (1 goroutine)          ║
                    ╚══════════════════════════╝
                               │
            ╔══════════════════╧══════════════════╗
            ║        Extension A                   ║
            ║                                      ║
            ║  ┌────────────────────────────────┐  ║
            ║  │ Stdin Writer Goroutine         │  ║
            ║  │ Reads: ext.inputCh             │  ║
            ║  │ Writes: ext.Cmd.StdinPipe()    │  ║
            ║  │ Exit: ctx.Done() or write err  │  ║
            ║  └────────────────────────────────┘  ║
            ║                                      ║
            ║  ┌────────────────────────────────┐  ║
            ║  │ Stdout Reader Goroutine       │  ║
            ║  │ Reads: ext.Cmd.StdoutPipe()   │  ║
            ║  │ Dispatches: client.dispatch() │  ║
            ║  │ Exit: ctx.Done(), EOF, err    │  ║
            ║  └────────────────────────────────┘  ║
            ║                                      ║
            ║  ┌────────────────────────────────┐  ║
            ║  │ Health Monitor Goroutine      │  ║
            ║  │ Reads: ext.Cmd.StderrPipe()   │  ║
            ║  │ Logs: fmt.Fprintf(os.Stderr)  │  ║
            ║  │ On EOF: ext.alive = false     │  ║
            ║  └────────────────────────────────┘  ║
            ║                                      ║
            ║  ┌────────────────────────────────┐  ║
            ║  │ Hot-Reload Watcher Goroutine  │  ║
            ║  │ Reads: fsnotify events        │  ║
            ║  │ Triggers: m.Reload()          │  ║
            ║  │ Exit: ctx.Done()              │  ║
            ║  └────────────────────────────────┘  ║
            ╚══════════════════════════════════════╝
```

---

## 4. JSONL Protocol Schema — `xor-agent/extension/protocol.go`

### Protocol Constants

```go
package extension

const (
    protocolVersion = "xor-2026-06-03"

    // Method names (Agent → Extension)
    MethodInitialize = "initialize"
    MethodToolsCall  = "tools/call"
    MethodHooksFire  = "hooks/fire"
    MethodShutdown   = "shutdown"

    // Event names (Extension → Agent, out-of-band notifications)
    EventToolList  = "tools/list"
    EventLog       = "log"
    EventProgress  = "progress"
    EventError     = "error"
)
```

### Message Wire Format

```go
// Envelope is the outer JSONL frame for every message in both directions.
// The id field correlates requests to responses.
type Envelope struct {
    ID     string          `json:"id"`               // correlation id (agent-generated on request)
    Method string          `json:"method,omitempty"` // present on requests only
    Params json.RawMessage `json:"params,omitempty"` // present on requests only
    Result json.RawMessage `json:"result,omitempty"` // present on success responses only
    Error  *ErrorObj       `json:"error,omitempty"`  // present on error responses only
}

// ErrorObj follows JSON-RPC error conventions.
type ErrorObj struct {
    Code    int    `json:"code"`
    Message string `json:"message"`
    Data    any    `json:"data,omitempty"`
}

// Standard error codes.
const (
    ErrCodeParse          = -32700
    ErrCodeInvalidRequest = -32600
    ErrCodeMethodNotFound = -32601
    ErrCodeInternal       = -32603

    // Extension-specific codes
    ErrCodeInitFailed     = 100
    ErrCodeToolNotFound   = 101
    ErrCodeToolExecution  = 102
    ErrCodeUnsupported    = 103
)
```

### Request/Response Types

```go
// ----- initialize -----

type InitializeParams struct {
    ProtocolVersion string         `json:"protocolVersion"`
    Config          map[string]any `json:"config,omitempty"`
}

type InitializeResult struct {
    ProtocolVersion string               `json:"protocolVersion"`
    Name            string               `json:"name"`
    Version         string               `json:"version,omitempty"`
    Capabilities    ExtensionCapabilities `json:"capabilities"`
}

// ----- tools/call -----

type ToolsCallParams struct {
    Name      string         `json:"name"`
    Arguments map[string]any `json:"arguments"`
}

type ToolResult struct {
    Content []ContentPart `json:"content"`
    IsError bool          `json:"isError"`
}

type ContentPart struct {
    Type string `json:"type"` // "text", "json", "image", "log"
    Text string `json:"text,omitempty"`
    Data any    `json:"data,omitempty"`
}

// ----- hooks/fire -----

type HooksFireParams struct {
    Event string         `json:"event"`
    Data  map[string]any `json:"data,omitempty"`
}

// ----- shutdown -----

type ShutdownParams struct {
    Reason string `json:"reason,omitempty"`
}
```

### Tool Registration Type

```go
// ToolRegistration is the tool descriptor sent in capabilities.
// It mirrors xor-agent/tools/ToolDefinition so the agent can register it.
type ToolRegistration struct {
    Name        string         `json:"name"`
    Description string         `json:"description"`
    InputSchema map[string]any `json:"inputSchema"`
}
```

### Complete Message Exchange Example

```json
// === HANDSHAKE ===

// Agent → Extension (stdin)
→ {"id":"init-1","method":"initialize","params":{"protocolVersion":"xor-2026-06-03","config":{"severity":"warning"}}}

// Extension → Agent (stdout)
← {"id":"init-1","result":{"protocolVersion":"xor-2026-06-03","name":"code-review","version":"1.0.0","capabilities":{"tools":[{"name":"code-review","description":"Run Go static analysis on files","inputSchema":{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}}],"hooks":["before_tool","after_tool"]}}}

// === TOOL CALL ===

// Agent → Extension
→ {"id":"exec-1","method":"tools/call","params":{"name":"code-review","arguments":{"path":"./main.go"}}}

// Extension → Agent
← {"id":"exec-1","result":{"content":[{"type":"text","text":"3 issues found: line 42: unused variable"}],"isError":false}}

// === ERROR CASE ===

→ {"id":"exec-2","method":"tools/call","params":{"name":"nonexistent","arguments":{}}}
← {"id":"exec-2","error":{"code":101,"message":"tool not found: nonexistent"}}

// === HOOK FIRING ===

// Agent → Extension (fire-and-forget, no response expected)
→ {"id":"hook-1","method":"hooks/fire","params":{"event":"before_tool","data":{"toolName":"read","args":{"/path":"./main.go"}}}}

// Extension → Agent (out-of-band progress notification)
← {"id":"progress-1","method":"progress","params":{"percent":50,"message":"analyzing..."}}

// === SHUTDOWN ===

→ {"id":"shutdown-1","method":"shutdown","params":{"reason":"user quit"}}
```

---

## 5. JSONL Client — `xor-agent/extension/client.go`

```go
type Client struct {
    mu      sync.Mutex
    nextID  int64 // atomic

    // pending maps request IDs to response channels.
    pending sync.Map // map[string]chan<- *Response

    // inputCh is the writer goroutine's input channel (shared across calls).
    inputCh chan<- []byte

    // We don't directly read stdout here; the stdout-reader goroutine calls dispatch().
}

func NewClient(inputCh chan<- []byte) *Client {
    return &Client{
        inputCh: inputCh,
    }
}

// Call sends a request and blocks until the response or context cancellation.
func (c *Client) Call(ctx context.Context, method string, params any) (*Response, error) {
    id := c.nextID()
    ch := make(chan *Response, 1)
    c.pending.Store(id, ch)
    defer c.pending.Delete(id)

    // Build envelope
    var paramsRaw json.RawMessage
    if params != nil {
        raw, err := json.Marshal(params)
        if err != nil {
            return nil, fmt.Errorf("marshal params: %w", err)
        }
        paramsRaw = raw
    }

    env := Envelope{
        ID:     id,
        Method: method,
        Params: paramsRaw,
    }
    msg, err := json.Marshal(env)
    if err != nil {
        return nil, fmt.Errorf("marshal envelope: %w", err)
    }

    // Send to stdin writer goroutine
    select {
    case c.inputCh <- msg:
    case <-ctx.Done():
        return nil, ctx.Err()
    }

    // Await response
    select {
    case resp := <-ch:
        return resp, nil
    case <-ctx.Done():
        return nil, ctx.Err()
    }
}

// dispatch is called by the stdout reader goroutine when a response arrives.
func (c *Client) dispatch(id string, raw json.RawMessage) {
    val, ok := c.pending.Load(id)
    if !ok {
        return // stale or notification, discard
    }
    ch := val.(chan *Response)

    var env Envelope
    if err := json.Unmarshal(raw, &env); err != nil {
        ch <- &Response{
            Error: &ErrorObj{Code: ErrCodeParse, Message: "malformed response"},
        }
        return
    }

    resp := &Response{
        ID:     env.ID,
        Result: env.Result,
        Error:  env.Error,
    }
    ch <- resp
}

// nextID generates a unique correlation ID.
func (c *Client) nextID() string {
    id := atomic.AddInt64(&c.nextID, 1)
    return fmt.Sprintf("x%d", id)
}
```

---

## 6. Go SDK — `xor-agent/extension/sdk.go`

The SDK lives in a separate importable package so extensions don't pull in the full agent codebase. In the workspace, this is `xor-extension/sdk/` — a fourth module at the workspace root.

### Workspace Layout

```
xor/
├── xor-extension/
│   ├── go.mod                       # module github.com/earendil-works/xor/xor-extension
│   ├── sdk/
│   │   ├── serve.go                 # Serve() entry point
│   │   ├── extension.go             # Extension struct, Tool struct, Hook struct
│   │   ├── context.go               # Context type (ctx.Exec, ctx.ReadFile, etc.)
│   │   ├── protocol.go              # SDK-side JSONL protocol handling
│   │   └── result.go                # Result, TextResult, ErrorResult helpers
│   └── go.sum
```

### SDK Surface

```go
package sdk

import (
    "context"
    "os/exec"
)

// Serve starts the extension protocol on stdin/stdout.
// It blocks until the parent closes stdin or sends shutdown.
func Serve(ext *Extension) {
    // JSONL decode from stdin
    // Dispatch methods (initialize, tools/call, hooks/fire, shutdown)
    // Encode responses to stdout
}

// Extension is the extension definition that the extension author provides.
type Extension struct {
    Name     string
    Version  string                 // optional, default "0.1.0"
    Tools    []Tool
    Hooks    []Hook
    Commands []Command
    Render   RenderHandler

    // OnInitialize is called during handshake with the agent's config.
    OnInitialize func(ctx context.Context, config map[string]any) error
}

// Tool is a single tool the extension exposes to the LLM.
type Tool struct {
    Name        string
    Description string
    Schema      map[string]any // JSON Schema for arguments

    // Execute is called when the agent invokes this tool.
    // It receives a context (which carries ctx.Exec, ctx.ReadFile, etc.)
    // and the parsed arguments from the agent.
    Execute func(ctx Context, args map[string]any) (*Result, error)
}

// Hook listens to agent lifecycle events.
type Hook struct {
    Event   string // "before_tool", "after_tool", "before_llm_call", "after_llm_call"
    Handler func(ctx Context, event *Event) error
}

// Command is a slash command available in the TUI editor.
type Command struct {
    Name        string   // "review", "scan", "format"
    Description string
    Args        []string // argument names for help display
    Execute     func(ctx Context, args []string) (*Result, error)
}

// RenderHandler formats a message for TUI display (custom rendering).
type RenderHandler func(ctx Context, message *Message) (string, error)

// Context carries sandboxed capabilities to the extension.
type Context struct {
    // Internal state
    requestContext context.Context
    extName        string
    logger         func(format string, args ...any)

    // The following are set by the agent during handshake or config:
    // Exec, ReadFile, WriteFile, Fetch, Getenv, Log, Progress
    Exec    func(ctx context.Context, command string, opts ...ExecOption) (string, error)
    ReadFile func(path string) (string, error)
    WriteFile func(path string, content string) error
    Fetch   func(url string, opts ...FetchOption) (*HTTPResponse, error)
    Getenv  func(key string) string
    Log     func(format string, args ...any)
    Progress func(percent int, message string)
    Config  func() map[string]any
}

// ---- Result builders ----

type Result struct {
    Content []ContentPart
    IsError bool
}

func TextResult(text string) *Result { ... }
func JSONResult(data any) *Result { ... }
func ErrorResult(err error) *Result { ... }
func MultiResult(parts ...ContentPart) *Result { ... }

type ContentPart struct {
    Type string // "text", "json", "image"
    Text string
    Data any
}

// ---- Event type for hooks ----

type Event struct {
    Name     string
    ToolCall *ToolCallInfo   // present for tool events
    LLMReq   *LLMRequestInfo // present for LLM call events
}

type ToolCallInfo struct {
    Name      string
    Arguments map[string]any
    Result    string // present for after_tool events
    Duration  time.Duration
}

type LLMRequestInfo struct {
    MessageCount int
    TokenEstimate int
}

// ---- ExecOption / FetchOption ----

type ExecOption func(*execConfig)
type FetchOption func(*fetchConfig)
```

### Example Extension (complete)

```go
// ~/.xor/extensions/code-review/main.go
package main

import (
    "github.com/earendil-works/xor/xor-extension/sdk"
)

func main() {
    sdk.Serve(&sdk.Extension{
        Name:    "code-review",
        Version: "1.0.0",
        Tools: []sdk.Tool{
            {
                Name:        "code-review",
                Description: "Run Go static analysis on files",
                Schema: map[string]any{
                    "type": "object",
                    "properties": map[string]any{
                        "path":   map[string]any{"type": "string", "description": "Path to file or directory"},
                        "severity": map[string]any{"type": "string", "enum": []string{"warning", "error"}},
                    },
                    "required": []string{"path"},
                },
                Execute: func(ctx sdk.Context, args map[string]any) (*sdk.Result, error) {
                    path, _ := args["path"].(string)

                    // Use the sandboxed context
                    out, err := ctx.Exec(ctx.RequestContext(), "go vet "+path)
                    if err != nil {
                        return sdk.TextResult("vet failed: " + err.Error()), nil
                    }

                    ctx.Log("reviewed %s", path)
                    return sdk.TextResult(out), nil
                },
            },
        },
        Hooks: []sdk.Hook{
            {
                Event: "before_tool",
                Handler: func(ctx sdk.Context, event *sdk.Event) error {
                    if event.ToolCall != nil {
                        ctx.Log("about to run tool: %s", event.ToolCall.Name)
                    }
                    return nil
                },
            },
        },
        OnInitialize: func(ctx context.Context, config map[string]any) error {
            // Read severity from profile config
            if sev, ok := config["severity"]; ok {
                fmt.Printf("code-review initialized with severity=%v\n", sev)
            }
            return nil
        },
    })
}
```

### Extension Module Dependency

The `xor-extension` module depends only on the Go standard library. It does NOT import `xor-agent` or `xor-llm`. This keeps extension binaries small and avoids module dependency conflicts.

```
xor-extension/go.mod:
    module github.com/earendil-works/xor/xor-extension
    go 1.23
    // zero external dependencies
```

---

## 7. Build/Compile Process — `xor-agent/extension/build.go`

### Development Compilation

```go
// compile builds one extension from source to cache.
func (m *ExtensionManager) compile(de *DiscoveredExt) error {
    if de.ShipEmbedded {
        return nil // already compiled, embedded in binary
    }
    if de.SourceDir == "" {
        return fmt.Errorf("extension %q has no source dir", de.Name)
    }

    // Ensure cache directory exists
    cacheDir := filepath.Dir(de.BinaryPath)
    if err := os.MkdirAll(cacheDir, 0755); err != nil {
        return fmt.Errorf("mkdir cache: %w", err)
    }

    // Determine Go binary path (respect GOROOT)
    goBin := runtime.GOROOT() + "/bin/go"
    if _, err := os.Stat(goBin); os.IsNotExist(err) {
        // Fallback to PATH
        goBin = "go"
    }

    // Build
    cmd := exec.Command(goBin, "build", "-o", de.BinaryPath, "-ldflags=-s -w", "./...")
    cmd.Dir = de.SourceDir
    cmd.Stderr = &stderrBuf{}

    if err := cmd.Run(); err != nil {
        return &CompileError{
            Name:   de.Name,
            Err:    err,
            Stderr: cmd.Stderr.(*stderrBuf).String(),
        }
    }

    return nil
}

// CompileError carries compilation failure details for TUI display.
type CompileError struct {
    Name   string
    Err    error
    Stderr string
}

func (e *CompileError) Error() string {
    return fmt.Sprintf("extension %q compile failed: %v\n%s", e.Name, e.Err, e.Stderr)
}
```

### Profile Extension Configuration

```yaml
# ~/.xor/profiles/default.yaml
extensions:
  code-review:
    enabled: true
    config:
      severity: warning
      exclude: ["vendor/"]
  vuln-scan:
    enabled: false  # disabled; won't be loaded
  custom-renderer:
    type: render
```

```go
// Extension profiles are resolved during LoadConfig → PlanFromConfig.
type ProfileExtension struct {
    Enabled *bool                  `yaml:"enabled"` // default true
    Type    ExtensionType          `yaml:"type,omitempty"` // optional override
    Config  map[string]any         `yaml:"config,omitempty"`
}

type ProfileExtensions map[string]ProfileExtension // key = extension name

// resolveExtConfig merges profile config for a named extension.
func (m *ExtensionManager) resolveExtConfig(name string) map[string]any {
    // Look up name in resolved profile extension config
    // Return map or nil
}
```

---

## 8. Ship Mode Embedding — `xor-agent/extension/ship.go`

### Embedding Extensions

In ship mode, the `xor ship` pipeline compiles each listed extension and embeds it into the main binary:

```go
// Code generation: build_plan.go generates this file at ship time.
//
// File: xor-cli/ship/embedded_extensions.go (auto-generated)
//go:generate xor ship embed

package ship

import "embed"

//go:embed extensions/*
var extensionBinaries embed.FS

// embeddedExtensions maps extension name → compiled binary data.
var EmbeddedExtensions = map[string][]byte{}

func init() {
    entries, _ := extensionBinaries.ReadDir("extensions")
    for _, e := range entries {
        data, _ := extensionBinaries.ReadFile("extensions/" + e.Name())
        EmbeddedExtensions[e.Name()] = data
    }
}
```

### Ship Pipeline Steps

```
1. Resolve profile + flags → BuildPlan
2. For each enabled extension:
   a. Locate source directory (project or user)
   b. Compile: GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o _build/ext/<name>
   c. Optionally, UPX-compress the binary for smaller embedding
3. Generate embedded_extensions.go with //go:embed directives
4. Generate custom main.go that uses the embedded extensions
5. Build the final standalone binary
6. (Optional) Package as OCI image
```

```go
// ShipPlan — extension-specific fields in the ship build.
type ShipPlan struct {
    Extensions  []string  // extension names to embed
    UPX         bool      // compress with upx before embedding
    UPXLevel    int       // --best (9) or --fast (1)
    TargetOS    string    // default runtime.GOOS
    TargetArch  string    // default runtime.GOARCH
    Output      string    // output binary path
}
```

---

## 9. Tool Registry Integration

### Registration Flow

When an extension completes handshake, its tools/hooks/commands are registered in the agent:

```go
func (m *ExtensionManager) registerCapabilities(ctx context.Context, ext *ManagedExtension) {
    m.mu.RLock()
    registry := m.registry
    m.mu.RUnlock()

    for _, t := range ext.Caps.Tools {
        // Wrap the extension tool call as an AgentTool
        tool := tools.ToolDefinition{
            Name:        t.Name,
            Description: t.Description,
            InputSchema: t.InputSchema,
            Execute:     m.makeExtensionToolExecutor(ext, t.Name),
        }
        registry.Register(tool)
    }

    // TODO: Hook registration when HookRegistry is implemented
    // TODO: Command registration when CommandRegistry is implemented
}

// makeExtensionToolExecutor creates an AgentTool.Execute function
// that forwards the call to the extension subprocess via JSONL.
func (m *ExtensionManager) makeExtensionToolExecutor(ext *ManagedExtension, toolName string) tools.ToolExecuteFn {
    return func(ctx context.Context, args map[string]any) (*tools.ToolResult, error) {
        resp, err := ext.Client.Call(ctx, "tools/call", map[string]any{
            "name":      toolName,
            "arguments": args,
        })
        if err != nil {
            return nil, fmt.Errorf("extension %q tools/call: %w", ext.Name, err)
        }

        // Parse result
        var tr ToolResult
        if err := json.Unmarshal(resp.Result, &tr); err != nil {
            return nil, fmt.Errorf("parse result: %w", err)
        }

        return &tools.ToolResult{
            Content: convertContent(tr.Content),
            IsError: tr.IsError,
        }, nil
    }
}
```

### Unregistration (on reload or shutdown)

```go
func (m *ExtensionManager) unregisterCapabilities(ctx context.Context, ext *ManagedExtension) {
    m.mu.RLock()
    registry := m.registry
    m.mu.RUnlock()

    for _, t := range ext.Caps.Tools {
        registry.Unregister(t.Name)
    }
}
```

The `ToolRegistry` interface must be extended with `Unregister`:

```go
// In xor-agent/tools/registry.go — updated
type ToolRegistry interface {
    Register(td ToolDefinition) error
    Unregister(name string) error
    Get(name string) (ToolDefinition, bool)
    List() []ToolDefinition
}
```

---

## 10. Error Isolation

Extension crashes must never crash the agent. The design ensures this at multiple levels:

| Level | Mechanism | Effect |
|-------|-----------|--------|
| Subprocess isolation | Separate OS process | Crash kills only the ext, agent sees stdout pipe close |
| Context cancellation | `context.WithCancel()` per extension | All 3 goroutines exit cleanly on crash |
| `alive` atomic | Health monitor detects stderr close | `alive.Store(false)` — agent stops sending to this ext |
| `GoRecovered()` | Panic recovery shim | Goroutine panic is logged, don't crash agent |
| Timeout on calls | `Client.Call` respects `ctx` | Stuck extension doesn't block agent forever |
| Tool wrapper | `makeExtensionToolExecutor()` catches errors | Returns `ToolResult{isError: true}` to LLM, agent continues |

### Crash Recovery Sequence

```
1. Extension subprocess crashes (SIGSEGV, nil pointer dereference, etc.)
2. stdout pipe closes → stdout reader goroutine's Decode() returns io.EOF
3. stderr pipe closes → health monitor sees EOF → ext.alive = false
4. Agent's next tool call to this extension:
   a. Client.Call tries to send to inputCh → inputCh blocks (no consumer)
   b. Or Client.Call's context times out
   c. makeExtensionToolExecutor returns error
   d. Agent sees ToolResult{isError: true} and reports to LLM
5. Reload can be triggered manually or via fsnotify (if source changed)
```

---

## 11. Files Summary

| File | Purpose |
|------|---------|
| `xor-agent/extension/types.go` | ExtensionType, ManagedExtension, ExtensionCapabilities |
| `xor-agent/extension/manager.go` | ExtensionManager — lifecycle, StartAll, Shutdown, Reload |
| `xor-agent/extension/client.go` | JSONL Client — request correlation via pending map |
| `xor-agent/extension/protocol.go` | Envelope types, method constants, params/results |
| `xor-agent/extension/discovery.go` | Discover(), search paths, compile + infer type |
| `xor-agent/extension/build.go` | compile(), CompileError, cache management |
| `xor-agent/extension/ship.go` | Ship mode embedding, ShipPlan |
| `xor-agent/extension/goroutines.go` | writeStdinLoop, readStdoutLoop, healthMonitor, GoRecovered |
| `xor-agent/extension/watcher.go` | Watch(), fsnotify-based hot reload |
| `xor-extension/sdk/serve.go` | sdk.Serve() entry point |
| `xor-extension/sdk/extension.go` | sdk.Extension, sdk.Tool, sdk.Hook, sdk.Command |
| `xor-extension/sdk/context.go` | sdk.Context type |
| `xor-extension/sdk/result.go` | sdk.Result, TextResult, ErrorResult helpers |

---

## 12. Implementation Milestones (from Phase 10)

| # | Deliverable | Effort |
|---|-------------|--------|
| 10.4.1 | `types.go` — types + constants | 0.5 day |
| 10.4.2 | `protocol.go` — Envelope, params/results, error codes | 1 day |
| 10.4.3 | `client.go` — Client with pending map | 1 day |
| 10.4.4 | `goroutines.go` — 3 lifecycle goroutines + GoRecovered | 1 day |
| 10.4.5 | `discovery.go` — 3-tier search, compile, infer type | 1 day |
| 10.4.6 | `manager.go` — ExtensionManager + StartAll/Shutdown/Reload | 2 days |
| 10.4.7 | `watcher.go` — fsnotify hot reload | 0.5 day |
| 10.4.8 | `build.go` — compile function, CompileError | 0.5 day |
| 10.4.9 | `ship.go` — ship embedding + code generation | 1 day |
| 10.4.10 | `xor-extension/sdk/` — sdk.Serve(), Extension, Tool, Context | 2 days |
| 10.4.11 | Tool registry integration (RegisterAllTools wiring) | 0.5 day |
| 10.4.12 | Tests + integration test with subprocess | 2 days |

**Total: ~13 days** over 2 calendar weeks (Phase 10).
