---
type: concept
status: draft
created: 2026-06-04
---

# Xor Snowball Implementation Phases

**Audience:** Implementation planning. Each phase builds on all prior phases (snowball) and ends with a concrete testable deliverable.

**Key:** `xor-*` names reference [[xor]] concept pages in the wiki inventory. See [[pi-feature-spec]] for full Pi feature inventory.

---

## Phase Overview

| # | Phase Name | Layer | Testable Deliverable | Est. Effort |
|---|-----------|-------|---------------------|-------------|
| 1 | LLM Foundation | llm | `go test ./xor-llm/...` passes with mock provider | 1-2 weeks |
| 2 | Agent Core + Print MVP | agent + cli | `xor -p "hello"` returns response | 2-3 weeks |
| 3 | Full Tool System | agent | `xor -p "read file.go"` reads, writes, edits files | 1-2 weeks |
| 4 | Session Persistence | agent | Session resume preserves messages across restarts | 1-2 weeks |
| 5 | Compaction & File Tracking | agent | Auto-compaction triggers on long context | 1 week |
| 6 | Extension System | agent | Custom tool extension loads and executes | 2-3 weeks |
| 7 | Sandbox Provider | agent | Bash commands route through local sandbox | 1 week |
| 8 | Config & Profiles | cli | `--profile minimal` loads correct settings | 1-2 weeks |
| 9 | Skills, Prompts & Context | agent | Skill injection visible in system prompt | 1 week |
| 10 | Bubble Tea TUI | cli | Interactive `xor` launches TUI, accepts input, shows response | 3-4 weeks |
| 11 | Additional LLM Providers | llm | `--provider openai` works end-to-end | 1 week |
| 12 | Ship Pipeline | cli | `xor ship --profile minimal` produces working binary | 1-2 weeks |
| 13 | TUI Polish | cli | Themes, keybindings, diff rendering, overlays | 1-2 weeks |
| 14 | Message Queue & Auto-Retry | cli | Transient errors auto-retry; follow-up messages work | 1 week |

**Total estimated: 18-25 weeks (4-6 months)**

---

## Phase 1: LLM Foundation

**Goal:** Core type system, provider abstraction, thinking support, and model metadata — zero external dependencies.

**Testable Deliverable:** `go test ./xor-llm/...` passes. Unit tests verify:
- Type construction and serialization (ContentBlock, Message, Usage)
- MockProvider implements Provider interface
- ThinkingLevel enum → budget mapping
- Model struct + Cost struct compile and behave correctly

**Dependencies:** None (stdlib only)

**Concept Pages:** [[xor-llm-message-types]], [[xor-llm-provider-system]], [[xor-llm-thinking]], [[xor-llm-model-system]]

**Key Packages/Files:**
- `xor-llm/types.go` — ContentBlock, Message, Request, Response, Usage, Role, Tool
- `xor-llm/provider.go` — Provider interface, ProviderRegistry interface
- `xor-llm/thinking.go` — ThinkingLevel, ThinkingConfig, budget maps
- `xor-llm/model.go` — Model struct, Cost struct
- `xor-llm/model_registry.go` — ModelRegistry interface, bundled model defs
- `xor-llm/util/uuid.go` — UUID v4 via `crypto/rand`
- `xor-llm/anthropic/provider.go` — Anthropic provider stub (types only, no HTTP yet)

**Key Interfaces/Types:**
```go
type ContentBlock struct { Type string; Text string; ... }
type Message struct { Role Role; Content []ContentBlock }
type Request struct { Model, System, Messages, Tools, ... }
type Response struct { Content []ContentBlock; Usage; StopReason }
type Provider interface {
  Complete(ctx context.Context, req *Request) (*Response, error)
  Name() string
}
type ProviderRegistry interface { Register(Provider); Get(name string) (Provider, bool); List() []Provider }
type ThinkingLevel int  // const (Off, Low, Medium, High, XHigh)
type ThinkingConfig struct { Level ThinkingLevel; BudgetTokens int }
type Model struct { ID string; Provider string; ContextWindow int; ... }
```

---

## Phase 2: Agent Core + Print Mode MVP

**Goal:** Minimal agent loop (mock provider → read tool → response) + print-mode CLI — the "hello world" of xor.

**Testable Deliverable:** `xor -p "hello"` processes a prompt through the agent loop and prints a response. Integration test verifies: mock provider injection → agent processes input → response returned.

**Dependencies:** Phase 1 (xor-llm types, Provider interface)

**Concept Pages:** [[xor-agent-loop]], [[xor-cli-interface]], [[xor-cli-modes]], [[xor-editor]]

**Key Packages/Files:**
- `xor-agent/agent.go` — Agent struct, NewAgent(), Prompt(), Shutdown()
- `xor-agent/agent_option.go` — AgentOption type + WithProvider(), WithTools()
- `xor-agent/lifecycle.go` — Lifecycle interface, LifecycleGroup
- `xor-agent/system_prompt.go` — SystemPrompt builder
- `xor-agent/tools/tool.go` — ToolDefinition, AgentTool, ToolResult types
- `xor-agent/tools/registry.go` — ToolRegistry interface
- `xor-agent/tools/read.go` — NewReadTool(ops ReadOperations) — just this one tool
- `xor-cli/flags.go` — CLIFlags + ParseFlags() (-p, --provider, --model, -h, -v)
- `xor-cli/modes/print.go` — Print mode (prompt → agent → stdout)
- `xor-cli/main.go` — Entry point (flag parse → mode dispatch)
- `xortest/mock_provider.go` — MockProvider + NewEchoProvider()

**Key Interfaces/Types:**
```go
type Agent struct { ... }
type AgentOption func(*agentConfig)
func NewAgent(provider xorllm.Provider, opts ...AgentOption) *Agent
func (a *Agent) Prompt(ctx context.Context, req *xorllm.Request) (*xorllm.Response, error)

type ToolDefinition struct { Name, Description string; Parameters json.Schema }
type AgentTool interface {
  Definition() ToolDefinition
  Execute(ctx context.Context, params json.RawMessage) *ToolResult
}
type ToolResult struct { Success bool; Output string; Error string }
type ToolRegistry interface { Register(tool AgentTool); Get(name string) (AgentTool, bool); List() []ToolDefinition }

type ReadOperations interface {
  ReadFile(path string) (string, error)
}
```

**Decision Record:**
- Agent loop is blocking/synchronous in Phase 2. Streaming and concurrency added in Phase 3/10.
- Single read tool only — full toolset in Phase 3.
- stdin piping works but editor/autocomplete deferred to Phase 10 (TUI).

---

## Phase 3: Full Tool System

**Goal:** All 7 built-in tools with operations interfaces, diff engine, truncation, mutation queue, and worker pool.

**Testable Deliverable:** `xor -p "read file.go and write to output.txt"` processes multi-tool turns. Unit tests verify: each tool's execute function, diff generation, truncation at 50KB/2000 lines, per-file mutation serialization.

**Dependencies:** Phase 2 (Agent core, ToolDefinition, ToolRegistry)

**Concept Pages:** [[xor-tool-system-architecture]], [[xor-file-tracking]] (partial — tracking added in Phase 5)

**Key Packages/Files:**
- `xor-agent/tools/operations.go` — Operations interfaces (ReadOps, WriteOps, BashOps, EditOps, GrepOps, FindOps, LsOps) + local implementations
- `xor-agent/tools/read.go`, `write.go`, `edit.go`, `bash.go`, `grep.go`, `find.go`, `ls.go`
- `xor-agent/tools/toolset.go` — RegisterAllTools(registry, ToolSetConfig)
- `xor-agent/tools/truncation.go` — 50KB/2000-line truncation engine
- `xor-agent/tools/diff.go` — Edit diff engine (unified diff)
- `xor-agent/tools/mutation_queue.go` — Per-file serialization queue (bounded semaphore)
- `xor-agent/tools/worker_pool.go` — Bounded goroutine pool for parallel tool execution
- `xor-agent/tools/path.go` — ExpandPath, ResolveToCwd, PathExists
- `xor-agent/hooks.go` — HookRegistry interface (stub for extension hooks)

**Key Interfaces/Types:**
```go
type Operations interface {
  ReadOps() ReadOperations
  WriteOps() WriteOperations
  BashOps() BashOperations
  // ...
}
type EditOperations interface {
  EditFile(path, old, new string) (diff string, err error)
}
type BashOperations interface {
  Execute(ctx context.Context, command string, timeout time.Duration) (stdout, stderr string, exitCode int, err error)
}
type ToolSetConfig struct {
  AllowTools bool; DenyTools bool // allowlist/denylist support
  MaxOutputSize int  // default 51200 (50KB)
  MaxOutputLines int // default 2000
}
```

**Testable Milestones:**
- Each tool has `TestXxxTool_Execute` unit tests using MockOps
- Mutation queue tested with concurrent writes to same file
- Diff engine tested with known before/after pairs

---

## Phase 4: Session Persistence

**Goal:** Session tree stored in Turso/libsql, with create/resume/list/tree operations. Messages durable across restarts.

**Testable Deliverable:** Start xor → send message → kill process → restart → `/resume` restores full conversation history. `/tree` shows parent→child session graph.

**Dependencies:** Phase 2 (Agent), Phase 3 (tools)

**Concept Pages:** [[xor-session-management]]

**Key Packages/Files:**
- `xor-agent/session/session.go` — Session struct, SessionID type
- `xor-agent/session/store.go` — SessionStore interface
- `xor-agent/session/store_turso.go` — libsql/Turso implementation
- `xor-agent/session/entry.go` — Entry types (user, assistant, tool, system, compaction, session_info)
- `xor-agent/session/tree.go` — Tree navigation (id/parentId traversal, branching summarization)

**Key Interfaces/Types:**
```go
type SessionID string
type Session struct {
  ID SessionID; ParentID *SessionID; Name string
  CreatedAt, UpdatedAt time.Time; Entries []Entry
}
type SessionStore interface {
  Create(parentID *SessionID) (*Session, error)
  Get(id SessionID) (*Session, error)
  Append(id SessionID, entry Entry) error
  List() ([]Session, error)
  Tree(id SessionID) (*SessionNode, error)
}
type Entry struct {
  ID string; Role Role; Content []ContentBlock
  Timestamp time.Time; Tokens int
}
type SessionNode struct {
  Session *Session
  Children []*SessionNode
}
```

**Decision Record:**
- **Turso/libsql** provides SQLite-compatible local storage with optional remote sync. Alternative: pure JSONL (simpler but no query capability). Going Turso first for structured queries on `/resume` search.
- Session auto-save to `~/.xor/sessions/` with `id.jsonl` naming convention.
- `/resume` uses basic substring search on entry content (upgraded to BM25/FTS5 in later phase).

---

## Phase 5: Compaction & File Tracking

**Goal:** Auto-compaction when context window approaches limit. File tracking maintains read/modified file lists across the session, included in compaction summary.

**Testable Deliverable:** Run a session with 10+ tool calls → compaction auto-triggers. Compaction entry appears in session. `/compact` manual trigger also works. File tracking accumulates across turns.

**Dependencies:** Phase 2 (Agent), Phase 4 (Session)

**Concept Pages:** [[xor-compaction]], [[xor-file-tracking]]

**Key Packages/Files:**
- `xor-agent/compaction.go` — Compaction logic: trigger check, summary generation, context replacement
- `xor-agent/compaction_watcher.go` — Background goroutine monitoring token usage
- `xor-agent/tools/file_tracking.go` — ReadFiles/ModifiedFiles tracking per-turn, cumulative across compactions

**Key Interfaces/Types:**
```go
type CompactionConfig struct {
  Auto bool; // enabled
  ReserveTokens int; // tokens to reserve for response
  KeepRecent int; // last N messages to keep verbatim
  TriggerRatio float64; // e.g. 0.75 = compact when 75% full
}
type CompactionSummary struct {
  Goals []string; Progress []string; Decisions []string
  NextSteps []string
  FileTracking struct {
    ReadFiles []string; ModifiedFiles []string
  }
}
```

**Testable Milestones:**
- Unit test: compaction summary generated from N tool-rich turns
- Unit test: file tracking accumulates across 5+ sequential tool calls
- Integration: mock provider returns long response → compaction trigger verified in session

---

## Phase 6: Extension System

**Goal:** Go subprocess extension protocol (JSONL), extension lifecycle management, hot-reload, and separate zero-dep SDK module for extension authors.

**Testable Deliverable:** Write a "hello world" extension in Go using `xor-extension/sdk`, compile it, register it — custom tool appears in agent. Hot-reload by modifying extension source.

**Dependencies:** Phase 2 (Agent), Phase 3 (ToolRegistry interface — Unregister), Phase 8 (Config — extensions.lock) needed for discovery paths

**Concept Pages:** [[xor-extension-system]], [[xor-default-plugins]]

**Key Packages/Files:**
- `xor-agent/extension/types.go` — ExtensionType, ManagedExtension, ExtensionCapabilities
- `xor-agent/extension/manager.go` — ExtensionManager: StartAll, Shutdown, Reload
- `xor-agent/extension/client.go` — JSONL client (sync.Map pending map, correlation)
- `xor-agent/extension/protocol.go` — Envelope types, method constants, error codes
- `xor-agent/extension/discovery.go` — 3-tier (project → user → ship-embedded)
- `xor-agent/extension/build.go` — compile(), cache management
- `xor-agent/extension/ship.go` — Ship-mode embedding, code generation
- `xor-agent/extension/goroutines.go` — 4 lifecycle goroutines (stdin writer, stdout reader, health monitor, panic recovery)
- `xor-agent/extension/watcher.go` — fsnotify hot-reload per extension
- `xor-agent/extension/embed.go` — Runtime extraction of embedded extensions
- `xor-extension/sdk/serve.go` — Serve() entry point
- `xor-extension/sdk/extension.go` — Extension, Tool, Hook, Command structs
- `xor-extension/sdk/context.go` — Context type (Exec, ReadFile, Fetch, Log, Progress, Config)
- `xor-extension/sdk/protocol.go` — SDK-side JSONL protocol handling
- `xor-extension/sdk/result.go` — Result, TextResult, ErrorResult builders

**Key Interfaces/Types:**
```go
type ExtensionCapabilities struct {
  Tools []ToolDefinition; Hooks []HookType; Commands []CommandDef
}
type ManagedExtension struct {
  Cmd *exec.Cmd; Client *Client; Capabilities ExtensionCapabilities
  Alive atomic.Bool; HealthTicker *time.Ticker
}
type Client struct {
  pending sync.Map // correlation ID → chan *Response
  mu sync.Mutex; stdin io.WriteCloser
}
type ExtensionManager struct {
  extensions map[string]*ManagedExtension
  discovery discovery.Strategy
}
```

**Decision Record:**
- **JSONL subprocess protocol** over Cap'n Proto (simpler, debuggable, no codegen dependency).
- Extension binary compiled on first load; cached until source changes.
- Hot-reload: fsnotify watches extension source directory; on change, cancels old ctx, builds, spawns new.

---

## Phase 7: Sandbox Provider

**Goal:** Tool operations routable through a sandbox provider interface. LocalProvider uses direct `os/exec`. Interface ready for gVisor/runsc-based sandbox as extension.

**Testable Deliverable:** `xor --sandbox local` routes bash commands through localized provider. Unit tests verify routing logic (sandboxed tools vs direct tools).

**Dependencies:** Phase 3 (Full tool system, Operations interfaces)

**Concept Pages:** [[xor-plugin-sandbox-architecture]], [[xor-plugin-sandbox-provider]]

**Key Packages/Files:**
- `xor-agent/sandbox/provider.go` — SandboxProvider interface
- `xor-agent/sandbox/local.go` — LocalProvider: direct os/exec
- `xor-agent/sandbox/router.go` — Tool routing: which tools route through sandbox vs direct

**Key Interfaces/Types:**
```go
type SandboxProvider interface {
  Name() string
  Execute(ctx context.Context, command string, opts ...SandboxOption) (*SandboxResult, error)
  Health() bool
  Close() error
}
type SandboxResult struct { Stdout, Stderr string; ExitCode int; Duration time.Duration }
type SandboxRouter struct {
  sandboxed map[string]bool // tool names that route through sandbox
  provider SandboxProvider
}
```

**Testable Milestones:**
- LocalProvider.Execute tested with echo, ls, cat
- Router tested: bash through sandbox, read/write direct
- Mock SandboxProvider for error-path testing

---

## Phase 8: Config System & Profile Inheritance

**Goal:** Four-layer config precedence (built-in → global → project → CLI flags), YAML profile files with `extends` inheritance, deep-merge semantics.

**Testable Deliverable:** `--profile minimal` loads a profile from `~/.xor/profiles/minimal.yaml` that overrides model, temperature, and tool settings. Extends chain resolves correctly.

**Dependencies:** Phase 2 (CLI flags), Phase 4 (Session config)

**Concept Pages:** [[xor-configuration]], [[xor-profiles]]

**Key Packages/Files:**
- `xor-cli/config.go` — Config struct, LoadConfig() with 4-layer merge
- `xor-cli/config/types.go` — Config types (ProviderConfig, ToolConfig, SessionConfig, etc.)
- `xor-cli/config/options_builder.go` — Config → AgentOption/CLIOption mapping
- `xor-cli/profiles/profile.go` — Profile struct, deep-merge logic, extends resolution
- `xor-cli/profiles/loader.go` — Profile discovery (builtin → global → project)
- `xor-cli/profiles/lock.go` — Extension lockfile management (`extensions.lock`)

**Key Interfaces/Types:**
```go
type Config struct {
  Provider ProviderConfig `yaml:"provider"`
  Tools    ToolConfig     `yaml:"tools"`
  Session  SessionConfig  `yaml:"session"`
  Thinking ThinkingConfig `yaml:"thinking"`
  Display  DisplayConfig  `yaml:"display"`
}
type Profile struct {
  Name string `yaml:"name"`
  Extends []string `yaml:"extends"` // profile names
  Provider ProviderConfig `yaml:"provider,omitempty"`
  // ... all config fields, nullable
}
// Merge: scalar wins, list replaces, map deep-merges, null unsets
func Merge(base, overlay *Profile) *Profile
```

**Config Precedence (highest to lowest):**
1. CLI flags (`--provider`, `--model`, `-p`, etc.)
2. Project config (`.xor/config.yaml`)
3. Global config (`~/.xor/config.yaml`)
4. Built-in defaults

---

## Phase 9: Skills, Prompts & Context Files

**Goal:** Agent Skills standard (description-loaded, progressive disclosure), prompt templates (`/command` with positional args), and AGENTS.md context file discovery.

**Testable Deliverable:** Place an AGENTS.md in project root → skills inject into system prompt. `/skill:librarian` loads skill on demand. `/summarize $1` template works with positional args.

**Dependencies:** Phase 2 (System prompt builder), Phase 8 (Config — discovery paths)

**Concept Pages:** [[xor-skill-system]], [[xor-prompt-templates]], [[xor-context-files]]

**Key Packages/Files:**
- `xor-agent/skills/skill.go` — Skill struct (frontmatter: name, description, triggers)
- `xor-agent/skills/loader.go` — SkillLoader: discovery (global + project + package), injection
- `xor-agent/prompts/template.go` — PromptTemplate struct (frontmatter: description, argument-hint)
- `xor-agent/prompts/loader.go` — Template discovery, autocomplete registration
- `xor-agent/context_files.go` — AGENTS.md/SYSTEM.md walker (up-directory tree)

**Key Interfaces/Types:**
```go
type Skill struct {
  Name string; Description string; Triggers []string
  SystemPrompt string // full prompt content
  PromptOnly bool     // when true, only description goes in system prompt
}
type SkillLoader interface {
  List() []Skill
  Load(name string) (*Skill, error)
  Inject(systemPrompt string) string // add active skills to prompt
}
type PromptTemplate struct {
  Name string; Description string; ArgumentHint string
  Template string // markdown with $1, $2, $@ placeholders
}
type ContextFileLoader interface {
  Walk(root string) ([]ContextFile, error)
}
```

---

## Phase 10: Bubble Tea TUI (Interactive Mode)

**Goal:** Full interactive terminal UI: input editor with autocomplete, message viewport with markdown rendering, footer with status, thinking indicator, slash commands, and session picker overlay.

**Testable Deliverable:** Run `xor` (no flags) → TUI launches → type a prompt → agent responds with markdown-rendered message → `/resume` shows session picker → enter interactive conversation.

**Dependencies:** Phase 2 (Agent loop), Phase 3 (Tools), Phase 4 (Session), Phase 5 (Compaction display), Phase 8 (Config)

**Concept Pages:** [[xor-tui-design]], [[xor-output-display]], [[xor-theme-system]], [[xor-keybindings]]

**Key Packages/Files:**
- `xor-cli/tui/app.go` — Top-level Model, Init(), Update(), View()
- `xor-cli/tui/app_init.go` — tea.Program creation, config wiring
- `xor-cli/tui/model.go` — AppModel root struct
- `xor-cli/tui/msg.go` — All Msg types (30)
- `xor-cli/tui/agent_cmd.go` — tea.Cmd wrappers (AgentCmd, StreamWatcher, CancelAgent)
- `xor-cli/tui/agent_bridge.go` — AgentOutputCh → program.Send() goroutine
- `xor-cli/tui/editor/editor.go` — EditorModel (textarea)
- `xor-cli/tui/editor/autocomplete.go` — @-fuzzy, /-slash completion
- `xor-cli/tui/editor/history.go` — ↑/↓ input history ring buffer
- `xor-cli/tui/view/main_view.go` — Overall layout
- `xor-cli/tui/view/messages.go` — MessageList component
- `xor-cli/tui/view/footer.go` — FooterBar (model, tokens, cost, git branch)
- `xor-cli/tui/view/thinking.go` — ThinkingIndicator (spinner + level border)
- `xor-cli/tui/messages/message_list.go` — Scrollable MessageListModel
- `xor-cli/tui/messages/markdown.go` — glamour markdown wrapper
- `xor-cli/tui/messages/tool_box.go` — Collapsible tool output boxes
- `xor-cli/tui/commands/slash_cmd.go` — /resume, /new, /tree dispatch
- `xor-cli/tui/overlay/session_picker.go` — /resume overlay
- `xor-cli/tui/overlay/tree_view.go` — /tree navigation overlay
- `xor-cli/tui/modes/interactive.go` — Interactive mode entry
- `xor-cli/tui/theme.go` — Style → lipgloss mapping (51→15 tokens)

**Key Interfaces/Types:**
```go
// AppModel is the root Bubble Tea Model
type AppModel struct {
  editor      EditorModel
  messages    MessageListModel
  footer      FooterModel
  thinking    ThinkingIndicator
  overlay     OverlayManager

  agent       *xoragent.Agent
  session     *xoragent.Session
  state       AppState // Idle, WaitingAgent, Streaming, Cancelling
}

// OverlayManager handles pluggable overlays
type OverlayManager struct {
  active Overlay
  stack  []Overlay
}
type Overlay interface {
  Init() tea.Cmd
  Update(tea.Msg) (Overlay, tea.Cmd)
  View() string
}
```

**TUI Features by Priority (this phase):**
- Must: editor + autocomplete, message viewport, markdown rendering, footer, thinking spinner
- Must: /resume, /new, /tree slash commands
- Must: Ctrl+C quit, Ctrl+D newline, Tab completion
- Should: collapsible tool boxes
- Deferred: sidebar, image rendering, help overlay (Phase 13)

---

## Phase 11: Additional LLM Providers

**Goal:** OpenAI (Responses API) and Google Gemini providers. `--provider openai` / `--provider google` switches at runtime.

**Testable Deliverable:** `xor -p "hello" --provider openai` returns response from OpenAI. Same for Google.

**Dependencies:** Phase 1 (Provider interface), Phase 2 (Print mode)

**Concept Pages:** (covered by [[xor-llm-provider-system]] and [[xor-llm-model-system]])

**Key Packages/Files:**
- `xor-llm/openai/provider.go` — OpenAI provider (Responses API)
- `xor-llm/openai/converter.go` — xor types ↔ OpenAI API types
- `xor-llm/google/provider.go` — Google Gemini provider
- `xor-llm/google/converter.go` — xor types ↔ Gemini API types

**Key Interfaces:**
```go
// Both implement xorllm.Provider from Phase 1
func NewOpenAIProvider(apiKey string, opts ...OpenAIOption) *OpenAIProvider
func NewGoogleProvider(apiKey string, opts ...GoogleOption) *GoogleProvider
```

---

## Phase 12: Ship Pipeline

**Goal:** `xor ship` command produces a standalone binary with embedded profile, extensions, and sandbox provider. 9-step pipeline, --self-test verification on target.

**Testable Deliverable:** `xor ship --profile minimal` → produces `xor-minimal` binary → run on fresh machine → `./xor-minimal -p "hello"` works.

**Dependencies:** Phase 8 (Profiles), Phase 6 (Extension embedding), Phase 7 (Sandbox embedding)

**Concept Pages:** [[xor-ship-system]]

**Key Packages/Files:**
- `xor-cli/profiles/ship.go` — Ship pipeline (9 steps)
- `xor-cli/options.go` — xorcli.Option types (WithEmbeddedProfile, WithEmbeddedExtensions, etc.)
- `xor-cli/self_test.go` — --self-test flag (verify embedded assets)
- `xor-cli/build_plan.go` — BuildPlan struct, PlanFromConfig()
- Generated: `embed_extensions.go`, `embed_profile.go` (auto-generated during ship)

**Ship Pipeline Steps:**
1. Parse config + profiles (resolve extends)
2. Resolve extension paths (3-tier discovery)
3. Compile extensions for target OS/arch
4. Determine sandbox provider
5. Pull container images (if sandbox required)
6. Generate `embed_*.go` files
7. Build final binary (`go build -tags ship ...`)
8. UPX compress (optional, `--compress`)
9. Cleanup build artifacts

**Key Interfaces/Types:**
```go
type BuildPlan struct {
  Profile     *Profile
  Extensions  []ExtensionRef
  Sandbox     SandboxRef
  TargetOS    string
  TargetArch  string
  Compress    bool
}
func PlanFromConfig(cfg *Config) (*BuildPlan, error)
func ExecuteShip(plan *BuildPlan) error
```

---

## Phase 13: TUI Polish

**Goal:** Theme system (51 color tokens, JSON format, dark/light), full keybinding customization, diff syntax highlighting, session overlay polish, sidebar file tree.

**Testable Deliverable:** Apply custom theme JSON → TUI colors change. Bind custom key `M-c` to `cmd:/compact` → keybinding works. Edit tool output shows colored unified diff.

**Dependencies:** Phase 10 (TUI), Phase 3 (Diff engine)

**Concept Pages:** [[xor-theme-system]], [[xor-keybindings]], [[xor-output-display]]

**Key Packages/Files (new or extended from Phase 10):**
- `xor-cli/tui/messages/diff_box.go` — DiffHighlight (green/red/gray lines)
- `xor-cli/tui/view/sidebar.go` — File tree sidebar
- `xor-cli/tui/overlay/help_view.go` — Keybinding reference overlay
- `xor-cli/tui/commands/model_picker.go` — Ctrl+P model cycling
- `xor-cli/tui/commands/thinking_picker.go` — Shift+Tab thinking level cycling
- `xor-cli/theme.go` — Theme loading, variable references, 256-color support
- `xor-cli/keybindings.go` — Custom keybinding loader (`keybindings.json`)

**Key Types:**
```go
type Theme struct {
  Name string `json:"name"`
  Description string `json:"description"`
  Colors struct {
    Background string `json:"background"`
    Text string `json:"text"`
    Primary string `json:"primary"`
    Success string `json:"success"`
    Warning string `json:"warning"`
    Error string `json:"error"`
    Surface string `json:"surface"`
    Border string `json:"border"`
    Dim string `json:"dim"`
    Accent string `json:"accent"`
    Code string `json:"code"`
    DiffInsert string `json:"diff_insert"`
    DiffDelete string `json:"diff_delete"`
    Selection string `json:"selection"`
    // ~51 total tokens, but many computed from these 14 base tokens
  } `json:"colors"`
  Fonts ThemeFonts `json:"fonts"`
}
```

---

## Phase 14: Message Queue & Auto-Retry

**Goal:** Steering messages (queued during agent streaming, delivered on idle), follow-up messages (batched), and transparent auto-retry for transient provider errors (429, 5xx, overloaded).

**Testable Deliverable:** Send follow-up message while agent is streaming → queued → delivered when streaming ends. Simulate 429 from provider → auto-retries with exponential backoff → succeeds.

**Dependencies:** Phase 2 (Agent), Phase 3 (Tool errors), Phase 10 (TUI queue delivery)

**Concept Pages:** [[xor-message-queue]], [[xor-auto-retry]]

**Key Packages/Files:**
- `xor-cli/message_queue.go` — Steering + follow-up queue (prioritized, delivery modes)
- `xor-cli/retry.go` — Auto-retry logic (exponential backoff, max attempts, abortable)

**Key Interfaces/Types:**
```go
type QueueMessage struct {
  Type QueueMessageType // steering, followUp
  Content string
  Priority int
  CreatedAt time.Time
}
type MessageQueue struct {
  steering []QueueMessage  // one-at-a-time, FIFO
  followUp []QueueMessage  // batched on idle
  mu sync.Mutex
}
type RetryConfig struct {
  MaxAttempts int           // default 3
  BaseDelay   time.Duration // default 1s
  MaxDelay    time.Duration // default 30s
  RetryableErrors []string  // "overloaded", "rate_limit", "5xx"
}
```

---

## Dependency Graph (Visual)

```
 Phase 1: xor-llm types + provider       (zero deps)
    │
 Phase 2: agent core + print mode         (needs P1)
    │
 ├───────────────────────┬────────────────┐
 │                       │                │
 ▼                       ▼                ▼
Phase 3: all tools      Phase 11:        Phase 6: extension
    │                    more providers   system
    │                                       │
    ▼                                       ▼
Phase 4: session        Phase 7: sandbox   │
    │                    provider           │
    │                       │               │
    ▼                       ▼               │
Phase 5: compaction      (tools route      │
    │                    through sandbox)   │
    │                                       │
    ▼                                       ▼
Phase 8: config + profiles ───────────── Phase 6 needs
    │                                   discovery paths
    │
    ▼
Phase 9: skills + prompts + context
    │
    ▼
Phase 10: Bubble Tea TUI ────────── needs P2, P3, P4, P5, P8
    │
    ▼
Phase 12: Ship pipeline ───────────── needs P6, P7, P8
    │
    ▼
Phase 13: TUI polish ───────────── needs P10, P3 (diff)
    │
    ▼
Phase 14: Message queue + retry ── needs P2, P3, P10
```

**Note:** Phases 3, 11, and 6 are independent from each other and could be parallelized (3→4→5 is a sequential chain; 6 and 11 are branch-offs from Phase 2).

---

## Testing Strategy Per Phase

| Phase | Test Level | Key Test |
|-------|-----------|----------|
| 1 | Unit | Type construction, mock provider round-trip |
| 2 | Integration | Agent + mock provider + read tool → response |
| 3 | Unit + Integration | Per-tool execute tests, multi-tool turn |
| 4 | Integration | Create → append → resume → verify entries |
| 5 | Integration | Long context triggers auto-compaction |
| 6 | Integration (subprocess) | Extension handshake, tool registration |
| 7 | Unit | Routing logic, mock sandbox provider |
| 8 | Unit | Profile merge, config precedence |
| 9 | Integration | Skill injection in system prompt |
| 10 | Integration (TUI) | AgentBridge concurrency, View rendering |
| 11 | Integration (live API) | OpenAI/Gemini Complete() |
| 12 | Integration (build) | Ship binary produces working executable |
| 13 | Visual | Theme loads, diff renders correctly |
| 14 | Unit + Integration | Queue ordering, retry backoff timing |
