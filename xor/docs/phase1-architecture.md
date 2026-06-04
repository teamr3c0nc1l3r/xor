# xor Phase 1 Architecture: Minimal Agent + Print Mode + 3 Tools

**Pass:** 1 — Architecture Design
**Layer:** xor-agent + xor-cli
**Deliverable:** Complete Go type/function signatures for all modules

---

## 1. Module Dependency Graph

```
xor-llm (existing)  ←  xor-agent (new)  ←  xor-cli (new)
```

- **xor-agent** imports `xorllm` → uses `Provider`, `Message`, `ContentBlock`, `Tool`, `Request`, `Response`, `ToolCall`, `ToolResult`
- **xor-cli** imports `xor-agent` + `xorllm` (for ProviderConfig) + `opencodego` (for provider creation)

---

## 2. xor-agent Module

**Module path:** `github.com/earendil-works/xor/xor-agent`
**go.mod requirement:** `github.com/earendil-works/xor/xor-llm v0.0.0`
**Replace:** `xor/xor-llm → ../xor-llm`

### 2.1 `xor-agent/types.go` — Configuration & Options

```go
package agent

import (
    "time"
    xorllm "github.com/earendil-works/xor/xor-llm"
)

// ---------------------------------------------------------------------------
// Agent state machine
// ---------------------------------------------------------------------------

// AgentState represents the current state of the agent loop.
type AgentState string

const (
    StateIdle      AgentState = "idle"
    StateThinking  AgentState = "thinking"   // awaiting LLM response
    StateExecuting AgentState = "executing"  // running tool calls
    StateDone      AgentState = "done"       // final response ready
)

// ---------------------------------------------------------------------------
// Agent configuration
// ---------------------------------------------------------------------------

// AgentConfig holds all configuration for creating an Agent.
type AgentConfig struct {
    // Provider is the LLM provider to use (required).
    Provider xorllm.Provider

    // Model is the model identifier (e.g., "claude-sonnet-4-20250514").
    // Required. Default: "claude-sonnet-4-20250514"
    Model string

    // MaxTokens is the maximum tokens for each LLM response.
    // Default: 8192
    MaxTokens int

    // SystemPrompt overrides the default system prompt.
    // When empty, a built-in default is used.
    SystemPrompt string

    // Temperature controls response randomness (0.0-1.0).
    // Nil means provider default.
    Temperature *float64

    // Verbose enables debug logging of internal agent state.
    Verbose bool
}

// DefaultAgentConfig returns an AgentConfig with sensible defaults.
func DefaultAgentConfig() AgentConfig {
    return AgentConfig{
        Model:     "claude-sonnet-4-20250514",
        MaxTokens: 8192,
    }
}

// AgentOption is a functional option for building AgentConfig.
type AgentOption func(*AgentConfig)

// WithProvider sets the LLM provider.
func WithProvider(p xorllm.Provider) AgentOption { ... }

// WithModel sets the model identifier.
func WithModel(m string) AgentOption { ... }

// WithMaxTokens sets the maximum output tokens.
func WithMaxTokens(n int) AgentOption { ... }

// WithSystemPrompt overrides the built-in system prompt.
func WithSystemPrompt(s string) AgentOption { ... }

// WithTemperature sets the temperature.
func WithTemperature(t float64) AgentOption { ... }

// WithVerbose enables verbose logging.
func WithVerbose(v bool) AgentOption { ... }
```

### 2.2 `xor-agent/agent.go` — Core Agent Struct & Loop

```go
package agent

import (
    "context"
    "encoding/json"
    "errors"
    "fmt"
    "log"
    "strings"
    "sync"

    xorllm "github.com/earendil-works/xor/xor-llm"
    "github.com/earendil-works/xor/xor-agent/tools"
)

// ---------------------------------------------------------------------------
// Agent
// ---------------------------------------------------------------------------

// Agent is the core agent loop. It manages conversation state, calls the LLM,
// executes tools, and loops until a final response is produced.
//
// Thread-safe: all public methods acquire a mutex.
type Agent struct {
    provider xorllm.Provider
    model    string
    cfg      AgentConfig

    messages []xorllm.Message
    state    AgentState
    registry *tools.ToolRegistry

    mu sync.Mutex
}

// NewAgent creates a new Agent from the given config.
// The config is validated; tools are loaded from the registry or defaults
// are created if registry is nil.
func NewAgent(cfg AgentConfig) *Agent { ... }

// ---------------------------------------------------------------------------
// Core loop
// ---------------------------------------------------------------------------

// Prompt sends a user message and runs the agent loop.
// Returns the final assistant Response when no more tool calls are needed.
// The response includes all content blocks (text + tool_use history).
//
// Flow:
//   1. Append user message to conversation
//   2. Build LLM request with system prompt + tool definitions
//   3. Call provider.Complete()
//   4. Parse response for tool_use blocks
//   5. If no tool_use → return response (state = done)
//   6. Execute each tool call (state = executing)
//   7. Append tool results as role:tool messages
//   8. Loop to step 2 (state = thinking)
func (a *Agent) Prompt(ctx context.Context, msg string) (*xorllm.Response, error) { ... }

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// buildSystemPrompt constructs the system prompt by concatenating:
//   1. Default system prompt (or override)
//   2. Tool descriptions and usage instructions
func (a *Agent) buildSystemPrompt() string { ... }

// defaultSystemPrompt returns the built-in agent prompt.
func (a *Agent) defaultSystemPrompt() string { ... }

// toolSchemas converts the agent's ToolDefinitions to xorllm.Tool slices
// for inclusion in the LLM request.
func (a *Agent) toolSchemas() []xorllm.Tool { ... }

// executeTool runs a single tool call and returns the result.
func (a *Agent) executeTool(ctx context.Context, call xorllm.ToolCall) *xorllm.ToolResult { ... }

// addToolResultMessage appends a tool result as a role:tool message.
func (a *Agent) addToolResultMessage(result *xorllm.ToolResult) { ... }

// ---------------------------------------------------------------------------
// State accessors
// ---------------------------------------------------------------------------

// State returns the current agent state.
func (a *Agent) State() AgentState { ... }

// Messages returns a copy of the current conversation messages.
func (a *Agent) Messages() []xorllm.Message { ... }

// Reset clears the conversation history and resets state to idle.
func (a *Agent) Reset() { ... }
```

### 2.3 `xor-agent/agent_loop.go` — Tool Execution Loop Detail

(May be inlined in agent.go or separated — design shows the loop logic)

```
Prompt(ctx, msg):
  a.mu.Lock()
  a.state = StateThinking
  a.messages += userMessage(msg)
  a.mu.Unlock()

  for {
    req = {
      Model:     a.model,
      Messages:  a.messages,
      System:    a.buildSystemPrompt(),
      MaxTokens: a.cfg.MaxTokens,
      Tools:     a.toolSchemas(),
    }

    resp, err = a.provider.Complete(ctx, req)
    if err → return nil, err

    a.messages += assistantMessage(resp.Content)

    calls = resp.ToolCalls()
    if len(calls) == 0 {
      a.state = StateDone
      return resp, nil
    }

    a.state = StateExecuting

    for each call in calls {
      result = a.executeTool(ctx, call)
      a.messages += toolResultMessage(result)
    }

    a.state = StateThinking
  }
```

### 2.4 `xor-agent/tools/types.go` — Tool Types

```go
package tools

import "context"

// ---------------------------------------------------------------------------
// ToolDefinition
// ---------------------------------------------------------------------------

// ToolDefinition describes a tool the agent can execute.
// Name and Description are exposed to the LLM; Execute is the implementation.
type ToolDefinition struct {
    // Name is a unique identifier for this tool (e.g., "read", "bash").
    Name string

    // Description explains what the tool does. Shown to the LLM.
    Description string

    // Parameters is a JSON Schema object describing the expected arguments.
    Parameters map[string]any
}

// ToolExecuteFn is the function signature for tool execution.
// Takes JSON-decoded parameters, returns text output or an error.
type ToolExecuteFn func(ctx context.Context, params map[string]any) (*ToolResult, error)

// ---------------------------------------------------------------------------
// ToolResult
// ---------------------------------------------------------------------------

// ToolResult contains the output of a single tool execution.
// Text is the human-readable output. IsError signals failure.
type ToolResult struct {
    // Text is the tool output as plain text.
    Text string

    // IsError indicates the tool encountered a failure.
    IsError bool
}

// ---------------------------------------------------------------------------
// ToolInstance
// ---------------------------------------------------------------------------

// ToolInstance pairs a ToolDefinition with its Execute function.
// This is the runtime object stored in the ToolRegistry.
type ToolInstance struct {
    Definition  ToolDefinition
    Execute     ToolExecuteFn
}
```

### 2.5 `xor-agent/tools/registry.go` — Tool Registry

```go
package tools

import (
    "fmt"
    "sync"
)

// ---------------------------------------------------------------------------
// ToolRegistry
// ---------------------------------------------------------------------------

// ToolRegistry manages a thread-safe collection of ToolInstances.
type ToolRegistry struct {
    mu    sync.RWMutex
    items map[string]ToolInstance
}

// New creates an empty ToolRegistry.
func New() *ToolRegistry { ... }

// WithDefaults creates a ToolRegistry pre-loaded with read, bash, and grep.
func WithDefaults() *ToolRegistry { ... }

// Register adds one or more tools to the registry.
// Returns error if a tool with the same name already exists.
func (r *ToolRegistry) Register(instances ...ToolInstance) error { ... }

// Get returns a tool by name. The bool is false if not found.
func (r *ToolRegistry) Get(name string) (ToolInstance, bool) { ... }

// List returns all registered tool definitions (for LLM schema injection).
func (r *ToolRegistry) List() []ToolDefinition { ... }

// Names returns the names of all registered tools.
func (r *ToolRegistry) Names() []string { ... }

// Size returns the number of registered tools.
func (r *ToolRegistry) Size() int { ... }
```

### 2.6 `xor-agent/tools/read.go` — Read Tool

```go
package tools

import (
    "bufio"
    "context"
    "fmt"
    "os"
    "strconv"
)

// ReadTool returns a ToolInstance for reading file contents.
//
// Parameters (JSON Schema):
//   path:   string (required) — file path
//   offset: integer (optional) — starting line number (1-indexed, default: 1)
//   limit:  integer (optional) — max lines to read (default: all)
//
// Output: file contents as text. Truncated to MaxBytes/MaxLines.
func ReadTool() ToolInstance { ... }

// readFile reads lines from a file with offset/limit support.
func readFile(path string, offset, limit int) (string, error) { ... }
```

### 2.7 `xor-agent/tools/bash.go` — Bash Tool

```go
package tools

import (
    "bytes"
    "context"
    "os/exec"
    "syscall"
    "time"
)

// BashTool returns a ToolInstance for executing shell commands.
//
// Parameters (JSON Schema):
//   command: string (required) — shell command to execute
//   timeout: integer (optional) — timeout in seconds (default: 30)
//
// Output: stdout + stderr combined. Truncated to MaxBytes/MaxLines.
// Exit code 0 means success; non-zero sets IsError=true.
func BashTool() ToolInstance { ... }
```

### 2.8 `xor-agent/tools/grep.go` — Grep Tool

```go
package tools

import (
    "bufio"
    "context"
    "fmt"
    "os"
    "path/filepath"
    "regexp"
    "strings"
)

// GrepTool returns a ToolInstance for searching file contents by pattern.
//
// Parameters (JSON Schema):
//   pattern: string (required) — regex search pattern
//   path:    string (optional) — file or directory to search (default: ".")
//   include: string (optional) — glob pattern to match filenames
//   exclude: string (optional) — glob pattern to exclude filenames
//
// Output: matching lines with file:line:content format.
// Truncated to MaxBytes/MaxLines.
func GrepTool() ToolInstance { ... }

// walkAndGrep walks a directory and applies grep to matching files.
func walkAndGrep(root string, pattern *regexp.Regexp, include, exclude string) (string, error) { ... }
```

### 2.9 `xor-agent/tools/truncation.go` — Output Truncation

```go
package tools

import (
    "fmt"
    "strings"
)

const (
    // MaxBytes is the maximum tool output size in bytes.
    MaxBytes = 50 * 1024 // 50 KB

    // MaxLines is the maximum tool output line count.
    MaxLines = 2000
)

// Truncate truncates tool output to MaxBytes and MaxLines.
// If truncated, appends a message indicating where to find full output.
// Returns the (possibly truncated) string and a bool indicating truncation.
func Truncate(text string) (string, bool) { ... }

// truncateByLines truncates to MaxLines.
func truncateByLines(text string) (string, bool) { ... }

// truncateByBytes truncates to MaxBytes.
func truncateByBytes(text string) (string, bool) { ... }
```

### 2.10 `xor-agent/agent_test.go` — Tests with Mock Provider

```go
package agent

import (
    "context"
    "encoding/json"
    "testing"

    xorllm "github.com/earendil-works/xor/xor-llm"
    "github.com/earendil-works/xor/xor-llm/mock"
    "github.com/earendil-works/xor/xor-agent/tools"
)

// TestAgent_BasicPrompt verifies a plain text response (no tool calls).
func TestAgent_BasicPrompt(t *testing.T) {
    mp := mock.New("test",
        mock.WithResponse(func(ctx context.Context, req *xorllm.Request) (*xorllm.Response, error) {
            return &xorllm.Response{
                ID:    "test_1",
                Model: req.Model,
                Role:  xorllm.RoleAssistant,
                Content: []xorllm.ContentBlock{
                    {Type: xorllm.ContentText, Text: "Hello from mock!"},
                },
                StopReason: "stop",
                Usage:      xorllm.Usage{InputTokens: 10, OutputTokens: 5},
            }, nil
        }),
    )

    agent := NewAgent(AgentConfig{
        Provider: mp,
        Model:    "test-model",
    })

    resp, err := agent.Prompt(context.Background(), "say hello")
    if err != nil { t.Fatal(err) }
    if resp.Text() != "Hello from mock!" {
        t.Errorf("got %q, want %q", resp.Text(), "Hello from mock!")
    }
    if agent.State() != StateDone {
        t.Errorf("state = %s, want %s", agent.State(), StateDone)
    }
}

// TestAgent_ToolExecution verifies tool call → execution → result cycle.
func TestAgent_ToolExecution(t *testing.T) {
    callCount := 0
    mp := mock.New("test",
        mock.WithResponse(func(ctx context.Context, req *xorllm.Request) (*xorllm.Response, error) {
            callCount++
            if callCount == 1 {
                // First call: return a tool_use block
                args, _ := json.Marshal(map[string]string{"path": "test.txt"})
                return &xorllm.Response{
                    ID:    "test_2",
                    Model: req.Model,
                    Role:  xorllm.RoleAssistant,
                    Content: []xorllm.ContentBlock{
                        {Type: xorllm.ContentText, Text: "Let me read that file."},
                        {
                            Type:      xorllm.ContentToolUse,
                            ToolUseID: "call_1",
                            ToolName:  "read",
                            Input:     args,
                        },
                    },
                    StopReason: "tool_use",
                    Usage:      xorllm.Usage{InputTokens: 15, OutputTokens: 10},
                }, nil
            }
            // Second call: return text response
            return &xorllm.Response{
                ID:    "test_3",
                Model: req.Model,
                Role:  xorllm.RoleAssistant,
                Content: []xorllm.ContentBlock{
                    {Type: xorllm.ContentText, Text: "File contents processed."},
                },
                StopReason: "stop",
                Usage:      xorllm.Usage{InputTokens: 20, OutputTokens: 5},
            }, nil
        }),
    )

    // Register a test read tool
    reg := tools.New()
    reg.Register(tools.ToolInstance{
        Definition: tools.ToolDefinition{
            Name:        "read",
            Description: "Read file contents",
            Parameters:  map[string]any{"type": "object"},
        },
        Execute: func(ctx context.Context, params map[string]any) (*tools.ToolResult, error) {
            return &tools.ToolResult{Text: "mock file content"}, nil
        },
    })

    agent := NewAgent(AgentConfig{
        Provider: mp,
        Model:    "test-model",
    })
    agent.registry = reg

    resp, err := agent.Prompt(context.Background(), "read test.txt")
    if err != nil { t.Fatal(err) }
    if resp.Text() != "File contents processed." {
        t.Errorf("got %q, want %q", resp.Text(), "File contents processed.")
    }
}

// TestAgent_ToolError tests that tool errors are reported back to the LLM.
func TestAgent_ToolError(t *testing.T) { ... }

// TestAgent_StateTransitions verifies idle → thinking → executing → done.
func TestAgent_StateTransitions(t *testing.T) { ... }

// TestAgent_Reset verifies Reset clears messages and sets state to idle.
func TestAgent_Reset(t *testing.T) { ... }

// TestTruncation verifies MaxBytes and MaxLines limits.
func TestTruncation(t *testing.T) { ... }
```

### 2.11 `xor-agent/go.mod`

```
module github.com/earendil-works/xor/xor-agent

go 1.23

require github.com/earendil-works/xor/xor-llm v0.0.0

replace github.com/earendil-works/xor/xor-llm => ../xor-llm
```

---

## 3. xor-cli Module

**Module path:** `github.com/earendil-works/xor/xor-cli`
**Dependencies:** xor-agent (transitively xor-llm), xor-llm (direct for ProviderConfig), opencodego

### 3.1 `xor-cli/flags.go` — CLI Flags

```go
package main

import (
    "flag"
    "fmt"
    "os"
)

// CLIFlags holds all parsed command-line flags.
type CLIFlags struct {
    // Prompt is the user message/query (-p or first positional arg).
    Prompt string

    // Model is the LLM model identifier.
    Model string

    // Provider is the LLM provider name.
    Provider string

    // Verbose enables debug output.
    Verbose bool

    // Version prints version info and exits.
    Version bool
}

// ParseFlags parses command-line flags using the stdlib flag package.
//
// Flags:
//   -p, --prompt    string    User prompt / query
//   --model         string    LLM model (default: "claude-sonnet-4-20250514")
//   --provider      string    LLM provider (default: "opencodego")
//   --verbose                 Enable verbose output
//   -v, --version             Print version and exit
//
// If -p is not set and a positional argument exists, it becomes the prompt.
// If neither -p nor positional arg is present, prints help and exits.
func ParseFlags() CLIFlags { ... }

// Usage prints the help message.
func (f CLIFlags) Usage() { ... }

// Validate checks flag consistency and returns an error if invalid.
func (f CLIFlags) Validate() error { ... }
```

### 3.2 `xor-cli/print.go` — Print Mode

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"

    agent "github.com/earendil-works/xor/xor-agent"
    "github.com/earendil-works/xor/xor-agent/tools"
    xorllm "github.com/earendil-works/xor/xor-llm"
    "github.com/earendil-works/xor/xor-llm/opencodego"
)

// PrintMode creates an agent with the read/bash/grep tools and the OpenCode Go
// provider, sends a single user prompt, prints the response, and exits.
//
// Flow:
//   1. Create OpenCode Go provider (reads OPENCODE_GO_API_KEY from env)
//   2. Create tool registry with read, bash, grep
//   3. Create Agent with config
//   4. Call agent.Prompt(ctx, flags.Prompt)
//   5. Print response text to stdout
//   6. If verbose, print token usage to stderr
func PrintMode(flags CLIFlags) error { ... }

// printResponse displays the agent response to the user.
func printResponse(resp *xorllm.Response, verbose bool) { ... }

// printUsage prints token usage info to stderr.
func printUsage(usage xorllm.Usage) { ... }
```

### 3.3 `xor-cli/main.go` — Entry Point

```go
package main

import (
    "context"
    "fmt"
    "os"
)

func main() {
    flags := ParseFlags()

    // Handle version flag.
    if flags.Version {
        fmt.Println("xor version 0.1.0")
        os.Exit(0)
    }

    // Validate flags.
    if err := flags.Validate(); err != nil {
        fmt.Fprintf(os.Stderr, "error: %v\n", err)
        os.Exit(1)
    }

    // Run print mode.
    if err := PrintMode(flags); err != nil {
        fmt.Fprintf(os.Stderr, "error: %v\n", err)
        os.Exit(1)
    }
}
```

### 3.4 `xor-cli/go.mod`

```
module github.com/earendil-works/xor/xor-cli

go 1.23

require (
    github.com/earendil-works/xor/xor-agent v0.0.0
    github.com/earendil-works/xor/xor-llm v0.0.0
)

replace (
    github.com/earendil-works/xor/xor-agent => ../xor-agent
    github.com/earendil-works/xor/xor-llm => ../xor-llm
)
```

---

## 4. Workspace Update

**File:** `/home/k/Git/Personal/caloric/xor/go.work`

```
go 1.23

use (
    ./xor-llm
    ./xor-agent
    ./xor-cli
)
```

---

## 5. JSON Schemas for Built-in Tools

### 5.1 Read Tool Schema

```json
{
  "type": "object",
  "properties": {
    "path": {
      "type": "string",
      "description": "File path to read"
    },
    "offset": {
      "type": "integer",
      "description": "Starting line number (1-indexed, default: 1)"
    },
    "limit": {
      "type": "integer",
      "description": "Maximum number of lines to read (default: all)"
    }
  },
  "required": ["path"]
}
```

### 5.2 Bash Tool Schema

```json
{
  "type": "object",
  "properties": {
    "command": {
      "type": "string",
      "description": "Shell command to execute"
    },
    "timeout": {
      "type": "integer",
      "description": "Timeout in seconds (default: 30)"
    }
  },
  "required": ["command"]
}
```

### 5.3 Grep Tool Schema

```json
{
  "type": "object",
  "properties": {
    "pattern": {
      "type": "string",
      "description": "Regex search pattern"
    },
    "path": {
      "type": "string",
      "description": "File or directory to search (default: current directory)"
    },
    "include": {
      "type": "string",
      "description": "Glob pattern to match filenames"
    },
    "exclude": {
      "type": "string",
      "description": "Glob pattern to exclude filenames"
    }
  },
  "required": ["pattern"]
}
```

---

## 6. Agent Loop Detail

### 6.1 Full Loop Pseudocode

```
Prompt(ctx, msg):
  ┌──────────────────────────────────────────────┐
  │ 1. Lock agent                                │
  │ 2. assert state == idle                      │
  │ 3. state = thinking                          │
  │ 4. messages += {role:user, content:[{text:msg}]} │
  │ 5. Unlock agent                              │
  └──────────────────────────────────────────────┘
                       │
                       ▼
  ┌──────────────────────────────────────────────┐
  │ LOOP:                                         │
  │  req = Request{                               │
  │    Model:     model,                          │
  │    Messages:  messages,                       │
  │    System:    buildSystemPrompt(),            │
  │    MaxTokens: maxTokens,                      │
  │    Tools:     toolSchemas(),                  │
  │  }                                            │
  │                                              │
  │  resp = provider.Complete(ctx, req)          │
  │  if err → return err                         │
  │                                              │
  │  messages += {role:assistant, content:resp.Content} │
  │                                              │
  │  calls = resp.ToolCalls()                    │
  │  if len(calls) == 0:                         │
  │    state = done                              │
  │    return resp                               │
  │                                              │
  │  state = executing                           │
  │  for each call in calls:                      │
  │    tool = registry.Get(call.Name)            │
  │    if not found → error result                │
  │                                              │
  │    params = json.Unmarshal(call.Arguments)   │
  │    result = tool.Execute(ctx, params)        │
  │                                              │
  │    content = truncate(result.Text)            │
  │    tr = ToolResult{                           │
  │      ToolUseID: call.ID,                      │
  │      Content:   jsonEncode(content),          │
  │      IsError:   result.IsError,               │
  │    }                                          │
  │    messages += toolResultMessage(tr)          │
  │                                              │
  │  state = thinking                             │
  │  ──► LOOP (next iteration) ──►               │
  └──────────────────────────────────────────────┘
```

### 6.2 System Prompt Template

```
You are xor, an AI coding assistant built with the xor agent framework.

You have access to the following tools:

{tool_descriptions}

Use these tools to help the user with their tasks. When you use a tool,
the result will be provided in a subsequent message. You can use tools
multiple times if needed.
```

---

## 7. File Tree (New Files Only)

```
xor/
├── go.work                              ← UPDATE
├── xor-agent/
│   ├── go.mod                           ← NEW
│   ├── agent.go                         ← NEW — Agent struct + Prompt()
│   ├── types.go                         ← NEW — AgentConfig, AgentOption, AgentState
│   ├── agent_test.go                    ← NEW — tests with MockProvider
│   └── tools/
│       ├── types.go                     ← NEW — ToolDefinition, ToolResult, ToolInstance
│       ├── registry.go                  ← NEW — ToolRegistry
│       ├── read.go                      ← NEW — ReadTool
│       ├── bash.go                      ← NEW — BashTool
│       ├── grep.go                      ← NEW — GrepTool
│       └── truncation.go               ← NEW — output truncation
└── xor-cli/
    ├── go.mod                           ← NEW
    ├── main.go                          ← NEW — entry point
    ├── flags.go                         ← NEW — flag parsing
    └── print.go                         ← NEW — print mode orchestration
```

---

## 8. Test Plan

| Test | File | What it verifies |
|------|------|------------------|
| `TestAgent_BasicPrompt` | `agent_test.go` | Plain text response, state transitions idle→thinking→done |
| `TestAgent_ToolExecution` | `agent_test.go` | Tool call cycle: LLM returns tool_use → tool executes → result fed back → LLM responds |
| `TestAgent_ToolError` | `agent_test.go` | Tool execution failure sets IsError, error message returned to LLM |
| `TestAgent_StateTransitions` | `agent_test.go` | All 4 state transitions: idle→thinking→executing→done |
| `TestAgent_Reset` | `agent_test.go` | Reset clears conversation, state back to idle |
| `TestTruncation` | `truncation_test.go` | MaxBytes (50KB) truncation, MaxLines (2000) truncation |
| `TestRegistry_RegisterGet` | `registry_test.go` | Registration, duplicate detection, get/list/names |
| `TestReadTool` | `read_test.go` | File reading, offset, limit, error on missing file |
| `TestBashTool` | `bash_test.go` | Command execution, timeout, error on bad command |
| `TestGrepTool` | `grep_test.go` | Pattern matching, directory walk, include/exclude filters |
| Manual: `xor -p "hello"` | CLI | End-to-end: agent creates, calls OpenCode Go, prints response |
| Manual: `xor -p "list .go files"` | CLI | Tool loop: grep run, results displayed |
| Manual: `xor -v` | CLI | Version flag prints and exits |

---

## 9. Key Design Decisions

### 9.1 ToolInstance wraps Definition + Execute together
Why: The registry stores both the schema (shown to LLM) and implementation together. This keeps a single source of truth—no separate tool definition and implementation maps.

### 9.2 ToolResult uses plain text
Why: Phase 1 tools (read, bash, grep) all produce text. Multi-block results (text + images) can be added later when tools need them.

### 9.3 xor-cli imports both xor-agent and xor-llm
Why: The CLI needs direct access to xor-llm's ProviderConfig and the opencodego provider package to create the provider instance. This is a thin import—the heavy lifting lives in xor-agent.

### 9.4 Truncation returns truncated text + bool
Why: The truncated text is immediately usable as LLM context. The bool lets callers decide whether to surface the truncation notice.

### 9.5 Agent uses sync.Mutex for thread safety
Why: While Phase 1 is single-turn, the mutex sets up for concurrent tool execution (Phase 2+) and safe multi-turn sessions.
