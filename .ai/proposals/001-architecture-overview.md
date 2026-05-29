# Proposal 001: Caloric Architecture Overview

**Status:** Draft
**Date:** 2026-05-29
**Author:** AI-assisted

## Motivation

Caloric is an AI coding agent and framework for building AI coding agents, written in Go. It is heavily inspired by [Pi](@home/k/.local/lib/node_modules/@earendil-works/pi-coding-agent/README.md)'s three-layer concentric architecture.

## Three-Layer Architecture

```
┌─────────────────────────────────────────────┐
│          caloric-cli (CLI Layer)             │
│  Terminal interface, TUI, interactive mode,  │
│  print/JSON/RPC modes                        │
│  ┌───────────────────────────────────────┐   │
│  │      caloric-agent (Agent Layer)       │   │
│  │  Agent harness: tool execution,        │   │
│  │  session management, agent loop,       │   │
│  │  extensions, skills, compaction        │   │
│  │  ┌─────────────────────────────────┐   │   │
│  │  │     caloric-llm (LLM Layer)      │   │   │
│  │  │  Provider abstraction, messages, │   │   │
│  │  │  streaming, tool formats,        │   │   │
│  │  │  token counting, caching         │   │   │
│  │  └─────────────────────────────────┘   │   │
│  └───────────────────────────────────────┘   │
└─────────────────────────────────────────────┘
```

## Layer Details

### 1. `caloric-llm` — Core LLM Library

The bottom layer provides a unified Go interface for interacting with LLM providers.

**Key interfaces:**

```go
// Provider defines the interface for LLM providers
type Provider interface {
    Name() string
    Models() ([]Model, error)
    Complete(ctx context.Context, req *Request) (*Response, error)
    CompleteStream(ctx context.Context, req *Request) (<-chan StreamEvent, error)
}

type Request struct {
    Model    string
    Messages []Message
    Tools    []Tool
    System   string
    Thinking *ThinkingConfig
    // ...
}

type Response struct {
    Messages  []Message
    Usage     Usage
    Thinking  string // optional
}

type Message struct {
    Role    Role
    Content []ContentBlock
}

type ContentBlock struct {
    Type     ContentType // text, tool_use, tool_result, thinking, image
    Text     string
    ToolCall *ToolCall
    ToolResult *ToolResult
    // ...
}
```

**Provider implementations:**
- Anthropic (Claude)
- OpenAI (GPT)
- Google (Gemini)
- OpenRouter
- Extensible via registration

**Key responsibilities:**
- Provider abstraction and registration
- Message construction and response parsing
- Streaming support
- Tool format conversion (provider-specific → unified → provider-specific)
- Token counting (using tiktoken-go or similar)
- Prompt caching headers
- Thinking/Extended thinking support

### 2. `caloric-agent` — Agent Framework

The middle layer provides the agent harness — the runtime for coding agents.

**Key types:**

```go
// Agent is the core agent loop
type Agent struct {
    LLM      caloric_llm.Provider
    Tools    map[string]Tool
    Session  *Session
    Hooks    Hooks
}

type Tool struct {
    Name        string
    Description string
    Schema      map[string]any
    Execute     func(ctx context.Context, args map[string]any) (string, error)
}

// Session manages conversation state
type Session struct {
    ID        string
    Messages  []caloric_llm.Message
    Metadata  map[string]any
}

// Hooks provide extension points
type Hooks struct {
    BeforeTool  []func(ctx context.Context, call ToolCall) error
    AfterTool   []func(ctx context.Context, call ToolCall, result string) error
    BeforeLLMCall []func(ctx context.Context, req *caloric_llm.Request) error
    AfterLLMCall  []func(ctx context.Context, req *caloric_llm.Request, resp *caloric_llm.Response) error
    OnError     []func(ctx context.Context, err error)
}
```

**Built-in tools (matching Pi's defaults):**
- `read` — Read files
- `write` — Write files
- `edit` — Edit files with targeted replacements
- `bash` — Execute shell commands
- `grep` — Search file contents
- `find` — Find files
- `ls` — List directory

**Key responsibilities:**
- Agent loop (LLM call → tool execution → feedback → repeat)
- Tool registration and execution
- Session management (create, save, resume)
- Message history management
- Context window compaction
- Hook/extension system
- Skill system (loading SKILL.md and appending to system prompt)

### 3. `caloric-cli` — Coding Agent CLI

The top layer provides the terminal interface.

**Modes:**
- `interactive` — TUI with editor, output display, thinking indicator
- `print` — Non-interactive: prompt → response → exit
- `json` — JSON-line event output for tooling
- `rpc` — Stdin/stdout JSONL protocol for process integration
- `embed` — Library mode (via caloric-agent directly)

**CLI commands:**
- `caloric` — Start interactive session (default)
- `caloric -p "prompt"` — Print mode
- `caloric --mode json` — JSON mode
- `caloric --mode rpc` — RPC mode
- `caloric --provider anthropic --model claude-sonnet-4`
- `caloric --session <path>` — Resume session
- `caloric --no-session` — Ephemeral mode

**Interactive mode features:**
- Message editor with common keybindings
- File auto-completion (@path)
- Thinking level indicator
- Token/cost display
- Session tree navigation

## Go Module Structure

```
caloric/
├── caloric-llm/
│   ├── go.mod
│   ├── provider.go          # Provider interface
│   ├── types.go             # Message, Request, Response, ContentBlock
│   ├── token/
│   │   └── counter.go       # Token counting
│   ├── anthropic/
│   │   └── provider.go      # Anthropic provider
│   ├── openai/
│   │   └── provider.go      # OpenAI provider
│   ├── google/
│   │   └── provider.go      # Google/Gemini provider
│   └── openrouter/
│       └── provider.go      # OpenRouter provider
│
├── caloric-agent/
│   ├── go.mod
│   ├── agent.go             # Core agent loop
│   ├── session.go           # Session management
│   ├── tools.go             # Tool interface + built-in tools
│   ├── hooks.go             # Hook system
│   ├── compaction.go        # Context window compaction
│   ├── skills.go            # Skill loading
│   ├── tools/
│   │   ├── read.go
│   │   ├── write.go
│   │   ├── edit.go
│   │   ├── bash.go
│   │   ├── grep.go
│   │   └── find.go
│   └── session/
│       ├── store.go         # Session storage (JSONL files)
│       └── tree.go          # Session tree/branching
│
├── caloric-cli/
│   ├── go.mod
│   ├── main.go              # CLI entry point
│   ├── config.go            # Configuration loading
│   ├── interactive/
│   │   ├── tui.go           # Terminal UI
│   │   ├── editor.go        # Message editor
│   │   └── render.go        # Output rendering
│   ├── print/
│   │   └── mode.go          # Print mode
│   ├── json/
│   │   └── mode.go          # JSON mode
│   └── rpc/
│       └── mode.go          # RPC mode
│
├── go.work                  # Go workspace
├── .ai/                     # AI project metadata
│   ├── thoughts/
│   ├── proposals/
│   └── references/
├── .llm-wiki/               # LLM Wiki
└── README.md
```

## Key Design Decisions

### 1. Go over TypeScript
- **Why:** Single binary distribution, no runtime dependencies, strong performance, excellent CLI tooling ecosystem
- **Trade-off:** Less dynamic extension capability than Pi's TypeScript runtime

### 2. Go Workspace for modules
- Use `go.work` to develop all three modules together
- Each module has its own `go.mod` for independent versioning
- `caloric-llm` has zero dependencies beyond Go stdlib + HTTP
- `caloric-agent` depends on `caloric-llm`
- `caloric-cli` depends on `caloric-agent`

### 3. Extension System
- Pi uses TypeScript extensions loaded at runtime via Jiti
- Go cannot do this natively. Options:
  - **Plugin approach:** Use Go's `plugin` package (Linux-only, same build env)
  - **Subprocess approach:** Extensions run as subprocesses communicating via stdin/stdout (like MCP)
  - **Wasmer/Wasm:** Extensions compiled to WASM (cross-platform, sandboxed)
  - **Config-driven:** Extensions defined via config files that wire up built-in behaviors

  **Recommended:** Start with **config-driven** + **subprocess approach** (WASI/WASM for future).

### 4. Session Format
- JSONL files with tree structure (matching Pi's approach)
- Each entry has `id` and `parentId` for branching
- Stored in `~/.caloric/sessions/` organized by working directory

### 5. Configuration
- `~/.caloric/config.yaml` (global)
- `.caloric/config.yaml` (project-local, overrides global)
- YAML over JSON for better readability in config files

## Implementation Plan

### Phase 1: Foundation (Weeks 1-2)
- [ ] Initialize Go workspace and module stubs
- [ ] Implement `caloric-llm` core types and Provider interface
- [ ] Implement Anthropic provider (primary provider)
- [ ] Basic token counting

### Phase 2: Agent Core (Weeks 3-4)
- [ ] Implement `caloric-agent` agent loop
- [ ] Implement built-in tools: read, write, edit, bash
- [ ] Session management with JSONL storage
- [ ] Context window tracking

### Phase 3: CLI (Weeks 5-6)
- [ ] Implement `caloric-cli` with print mode
- [ ] Implement basic interactive mode (bubbletea or similar TUI)
- [ ] Configuration loading
- [ ] Provider selection

### Phase 4: Advanced Features (Weeks 7-8)
- [ ] Session branching and tree navigation
- [ ] Compaction/summarization
- [ ] Additional providers (OpenAI, Google)
- [ ] Extension/skill system

### Phase 5: Polish (Weeks 9-10)
- [ ] Interactive mode polish (editor, keybindings, themes)
- [ ] RPC mode
- [ ] JSON mode
- [ ] Documentation and examples

## Open Questions

1. **Extension system:** What's the right approach for Go? WASM? Subprocess? 
2. **TUI library:** bubbletea? tview? termui? Custom built on termbox?
3. **LLM provider SDKs:** Use official Go SDKs or raw HTTP? (e.g., openai-go, anthropic-go? Or build our own thin client?)
4. **Token counting:** How to accurately count tokens across providers? Use tiktoken-go? Provider APIs?
5. **Session format:** JSONL matching Pi, or something Go-native like protobuf/gob?

## References

- [[Pi Coding Agent README|sources/SRC-2026-05-29-002]]
- [[Pi Coding Agent package.json|sources/SRC-2026-05-29-003]]
- [[Pi Architecture Overview|sources/SRC-2026-05-29-004]]
- [[caloric]] entity page
- [[three-layer-architecture]] concept
- [[agent-harness]] concept
- [[llm-library]] concept
