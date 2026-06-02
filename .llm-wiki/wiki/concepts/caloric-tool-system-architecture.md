---
type: concept
status: draft
created: 2026-05-29
layer: agent
parent: caloric-agent
supersedes: caloric-tool-system
---

# caloric-agent: Tool System Architecture (Deep Dive)

**Source:** Pi's compiled tool module analysis (dist/core/tools/)

This captures Pi's tool system architecture at the implementation level — the patterns, types, and design decisions — for faithful Go porting.

---

## 1. Architecture Overview

Pi's tool system has four layers:

```
┌──────────────────────────────────────────────────┐
│               Agent Loop (consumer)               │
│  Calls AgentTool[], receives AgentToolResult[]    │
├──────────────────────────────────────────────────┤
│              ToolDefinition (rich)                │
│  Extension-facing: name, schema, execute,         │
│  renderCall, renderResult, promptSnippet,         │
│  promptGuidelines, executionMode, renderShell,    │
│  prepareArguments                                 │
├──────────────────────────────────────────────────┤
│              AgentTool (lean)                     │
│  Runtime-facing: type, name, description,         │
│  parameters, label, execute, prepareArguments,    │
│  executionMode                                    │
│  ┌────────────────────────────────────────────┐   │
│  │  Built-in Tools (7)                        │   │
│  │  read  write  edit  bash  grep  find  ls   │   │
│  │  Each: *Operations interface + factory     │   │
│  └────────────────────────────────────────────┘   │
├──────────────────────────────────────────────────┤
│              Infrastructure Layer                 │
│  Truncation │ Mutation Queue │ Diff │ Path Utils │
│  Render Utils │ Output Accumulator               │
└──────────────────────────────────────────────────┘
```

---

## 2. The Two-Tier Type System

Pi decouples the *extension-facing definition* from the *runtime tool*. This is the single most important architectural pattern to port.

### ToolDefinition (extension-facing, rich)

```typescript
interface ToolDefinition<TParams, TDetails, TState> {
  name: string;
  label: string;
  description: string;
  promptSnippet?: string;                    // One-liner for "Available tools" section
  promptGuidelines?: string[];               // Guidelines bullets in system prompt
  parameters: TParams;                       // TypeBox JSON Schema
  renderShell?: "default" | "self";          // Who controls the shell framing
  prepareArguments?: (args: unknown) => Params; // Old-session compat shim
  executionMode?: "sequential" | "parallel"; // Per-tool concurrency override
  execute(...): Promise<AgentToolResult<TDetails>>;
  renderCall?(...): Component;               // TUI: tool call display
  renderResult?(...): Component;             // TUI: tool result display
}
```

### AgentTool (runtime-facing, lean)

```typescript
interface AgentTool<TParams, TDetails> extends Tool<TParams> {
  label: string;
  prepareArguments?: (args: unknown) => Params;
  execute(...): Promise<AgentToolResult<TDetails>>;
  executionMode?: "sequential" | "parallel";
}
```

**Bridge:** `wrapToolDefinition(definition)` converts a `ToolDefinition` into an `AgentTool`. `createToolDefinitionFromAgentTool(tool)` goes the other way.

### Caloric Go Translation

```go
// ToolDefinition — the rich, registration-facing type (for config & SDK users)
type ToolDefinition struct {
    Name             string
    Label            string
    Description      string
    Parameters       map[string]any   // JSON Schema
    ExecutionMode    ExecutionMode
    Execute          ToolExecuteFn
}

// AgentTool — the lean, runtime-facing type (what the agent loop calls)
type AgentTool struct {
    Definition           ToolDefinition       // linked at registration time
    ToolCallID           string               // set per invocation
}

// ToolResult — the return type from any tool
type ToolResult struct {
    Content    []ContentBlock
    Details    map[string]any
    IsError    bool
    Terminate  bool       // hint to stop after this batch
}

// ToolExecuteFn — the actual execution function
type ToolExecuteFn func(ctx context.Context, params map[string]any) (*ToolResult, error)
```

---

## 3. The Operations Plugin Pattern

Every built-in tool has a **pluggable operations interface** that abstracts I/O. Default = local filesystem, but can be swapped for SSH, containers, sandboxes, etc.

```
Tool ──uses──▶ Operations Interface ──implements──▶ DefaultOps (local)
                                       ──implements──▶ SSHOps (remote)
                                       ──implements──▶ SandboxOps (container)
```

### ReadOperations

```go
type ReadOperations interface {
    ReadFile(absolutePath string) ([]byte, error)
    Access(absolutePath string) error
    DetectImageMimeType(absolutePath string) (string, error) // optional
}
```

### WriteOperations

```go
type WriteOperations interface {
    WriteFile(absolutePath string, content string) error
    Mkdir(dir string) error
}
```

### EditOperations

```go
type EditOperations interface {
    ReadFile(absolutePath string) ([]byte, error)
    WriteFile(absolutePath string, content string) error
    Access(absolutePath string) error
}
```

### BashOperations

```go
type BashOperations interface {
    Exec(command string, cwd string, opts ExecOptions) ExecResult
}

type ExecOptions struct {
    OnData  func(data []byte)    // streaming output callback
    Signal  context.Context      // cancellation
    Timeout time.Duration
    Env     map[string]string
}

type ExecResult struct {
    ExitCode int
}
```

### GrepOperations

```go
type GrepOperations interface {
    IsDirectory(absolutePath string) (bool, error)
    ReadFile(absolutePath string) (string, error)
}
```

### FindOperations

```go
type FindOperations interface {
    Exists(absolutePath string) (bool, error)
    Glob(pattern string, cwd string, opts GlobOptions) ([]string, error)
}

type GlobOptions struct {
    Ignore []string
    Limit  int
}
```

### LsOperations

```go
type LsOperations interface {
    Exists(absolutePath string) (bool, error)
    Stat(absolutePath string) (FileInfo, error)
    Readdir(absolutePath string) ([]string, error)
}
```

### Factory Functions

Each tool has a constructor that takes cwd + options:

```go
func NewReadTool(cwd string, opts ReadToolOptions) AgentTool
func NewWriteTool(cwd string, opts WriteToolOptions) AgentTool
func NewEditTool(cwd string, opts EditToolOptions) AgentTool
func NewBashTool(cwd string, opts BashToolOptions) AgentTool
func NewGrepTool(cwd string, opts GrepToolOptions) AgentTool
func NewFindTool(cwd string, opts FindToolOptions) AgentTool
func NewLsTool(cwd string, opts LsToolOptions) AgentTool
```

---

## 4. Tool Schemas (JSON Schema for LLM)

Each tool defines its parameter schema that gets injected into the system prompt.

### read

```json
{
  "type": "object",
  "properties": {
    "path":        {"type": "string"},
    "offset":      {"type": "integer"},
    "limit":       {"type": "integer"}
  },
  "required": ["path"]
}
```

**Details:** `TruncationResult` — reports how output was truncated.

### write

```json
{
  "type": "object",
  "properties": {
    "path":    {"type": "string"},
    "content": {"type": "string"}
  },
  "required": ["path", "content"]
}
```

**Details:** none (undefined).

### edit

```json
{
  "type": "object",
  "properties": {
    "path":  {"type": "string"},
    "edits": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "oldText": {"type": "string"},
          "newText": {"type": "string"}
        },
        "required": ["oldText", "newText"]
      }
    }
  },
  "required": ["path", "edits"]
}
```

**Details:** `{ diff: string, patch: string, firstChangedLine?: number }`

### bash

```json
{
  "type": "object",
  "properties": {
    "command": {"type": "string"},
    "timeout": {"type": "integer"}
  },
  "required": ["command"]
}
```

**Details:** `{ truncation?: TruncationResult, fullOutputPath?: string }`

### grep

```json
{
  "type": "object",
  "properties": {
    "pattern":    {"type": "string"},
    "path":       {"type": "string"},
    "glob":       {"type": "string"},
    "ignoreCase": {"type": "boolean"},
    "literal":    {"type": "boolean"},
    "context":    {"type": "integer"},
    "limit":      {"type": "integer"}
  },
  "required": ["pattern"]
}
```

**Details:** `{ truncation?, matchLimitReached?, linesTruncated? }`

### find

```json
{
  "type": "object",
  "properties": {
    "pattern": {"type": "string"},
    "path":    {"type": "string"},
    "limit":   {"type": "integer"}
  },
  "required": ["pattern"]
}
```

**Details:** `{ truncation?, resultLimitReached? }`

### ls

```json
{
  "type": "object",
  "properties": {
    "path":  {"type": "string"},
    "limit": {"type": "integer"}
  }
}
```

**Details:** `{ truncation?, entryLimitReached? }`

---

## 5. Infrastructure Modules

### Truncation (shared)

```go
const DEFAULT_MAX_LINES = 2000
const DEFAULT_MAX_BYTES = 50 * 1024   // 50KB
const GREP_MAX_LINE_LENGTH = 500

type TruncationStrategy int
const (
    TruncateHead TruncationStrategy = iota  // keep beginning (read, grep, find, ls)
    TruncateTail                             // keep end (bash)
)

type TruncationResult struct {
    Content              string
    Truncated            bool
    TruncatedBy          string  // "lines" | "bytes" | ""
    TotalLines           int
    TotalBytes           int
    OutputLines          int
    OutputBytes          int
    LastLinePartial      bool
    FirstLineExceedsLimit bool
    MaxLines             int
    MaxBytes             int
}

func TruncateHead(content string, opts TruncationOptions) TruncationResult
func TruncateTail(content string, opts TruncationOptions) TruncationResult
func TruncateLine(line string, maxChars int) (string, bool)
func FormatSize(bytes int) string
```

### File Mutation Queue

Serializes edits to the same file so concurrent tool calls don't race:

```go
// Operations targeting different files run in parallel.
// Operations targeting the same file are serialized.
func WithFileMutationQueue(filePath string, fn func() error) error
```

### Edit Diff Engine

Separate from the edit tool itself — used by both execution and preview rendering:

```go
// Core text operations
func DetectLineEnding(content string) string    // "\n" or "\r\n"
func NormalizeToLF(text string) string
func RestoreLineEndings(text string, ending string) string
func StripBOM(content string) (bom string, text string)

// Fuzzy matching (for edit tool resilience)
type FuzzyMatchResult struct {
    Found               bool
    StartIndex          int
    EndIndex            int
    UsedFuzzyMatch      bool
    ContentForReplacement string
}

func FindEditTarget(content string, oldText string) FuzzyMatchResult

// Multi-edit application (all edits matched against same original, applied in reverse)
func ApplyEditsToNormalizedContent(content string, edits []Edit, path string) AppliedEditsResult

// Diff generation
func GenerateUnifiedPatch(path, oldContent, newContent string, contextLines int) string
func GenerateDiffString(oldContent, newContent string, contextLines int) DiffResult

// Previews (read file, compute diff, return without writing)
func ComputeEditsDiff(path string, edits []Edit, cwd string) (*DiffResult, error)
```

### Output Accumulator

Streaming output buffer for bash tool — keeps rolling tail in memory, spills to temp file on overflow:

```go
type OutputAccumulator struct { ... }

func NewOutputAccumulator(opts OutputAccumulatorOptions) *OutputAccumulator
func (a *OutputAccumulator) Append(data []byte)
func (a *OutputAccumulator) Finish()
func (a *OutputAccumulator) Snapshot(persistIfTruncated bool) OutputSnapshot
func (a *OutputAccumulator) CloseTempFile() error
```

### Path Utilities

```go
func PathExists(filePath string) (bool, error)
func ExpandPath(filePath string) string
func ResolveToCwd(filePath string, cwd string) string
func ResolveReadPath(filePath string, cwd string) (string, error)
```

---

## 6. Tool Setup Helpers

Pi provides convenience functions for creating standard tool sets:

| Function | Tools Included | Use Case |
|----------|---------------|----------|
| `createCodingTools(cwd, opts)` | read, write, edit, bash, grep, find, ls | Full coding agent |
| `createReadOnlyTools(cwd, opts)` | read, grep, find, ls | Review-only mode |
| `createAllTools(cwd, opts)` | All 7 as Record<ToolName, Tool> | Explicit registration |

Bulk constructor pattern in Go:

```go
func CreateCodingTools(cwd string, opts *ToolOptions) []AgentTool
func CreateReadOnlyTools(cwd string, opts *ToolOptions) []AgentTool
func CreateAllTools(cwd string, opts *ToolOptions) map[ToolName]AgentTool
```

---

## 7. Tool Execution Mode

Each tool can declare its concurrency preference:

```go
type ExecutionMode string
const (
    ExecutionModeDefault    ExecutionMode = ""           // use agent default
    ExecutionModeSequential ExecutionMode = "sequential"  // one-at-a-time
    ExecutionModeParallel   ExecutionMode = "parallel"    // can run concurrently
)
```

File-mutating tools (edit, write) should use the **file mutation queue** for safety rather than forcing sequential mode.

---

## 8. Rendering Architecture (for Caloric CLI)

Each tool can optionally define:
- `RenderCall` — shown when the LLM requests the tool
- `RenderResult` — shown when the tool returns

The `renderShell` field controls framing:
- `"default"` (default) — the agent wraps output in a styled box (color-coded: pending/success/error)
- `"self"` — the tool renders its own complete shell

In Go TUI:

```go
type ToolRenderer interface {
    RenderCall(params map[string]any, theme Theme) []string
    RenderResult(result *ToolResult, expanded bool, theme Theme) []string
}
```

---

## 9. Configuration

```yaml
agent:
  tools:
    read:
      autoResizeImages: true
    bash:
      commandPrefix: "set -e"
      shellPath: "/bin/bash"
    find:
      defaultLimit: 100
    grep:
      defaultLimit: 50
```

Each tool gets per-instance options passed to its factory function.

---

## References

- [[pi-feature-spec]] §7
- [[caloric-agent-loop]]
- [[caloric-output-display]]
- [[caloric-compaction]]
