# Unified Architecture: Session Storage, Extensions & Skills

> Covers Snowball Phases 3 (Session), 5 (Extensions + Agent SDK), and 8 (Skills/Prompts/Context)

---

## Overview

Three phases that together give xor persistent memory, a plugin system, and structured knowledge loading.
They share a common thread: **JSONL** for data format, **directory-based discovery** for locating resources, and
**progressive disclosure** from metadata to full content.

| Phase | What | Layer | Key Pattern |
|-------|------|-------|-------------|
| 3 | Session storage & tree navigation | `xor-agent/session/` | JSONL files, parentId branching |
| 5 | Extension system & Go SDK | `xor-agent/extension/`, `xor-extension/sdk/`, `xor-sdk/go/` | JSONL over stdin/stdout, subprocess lifecycle |
| 8 | Skills, prompts & context files | `xor-agent/skills/`, `xor-agent/prompts/`, `xor-agent/context/` | Directory scanning, progressive disclosure |

---

## Module & Directory Layout

```
xor/
├── go.work                                    # workspace (add xor-extension, xor-sdk/go)
├── xor-agent/
│   ├── go.mod
│   ├── agent.go                               # existing Agent
│   ├── types.go                               # existing AgentConfig, AgentState
│   ├── session/              ★ Phase 3
│   │   ├── session.go                        # Session struct, SessionID type
│   │   ├── store.go                          # SessionStore interface
│   │   ├── store_file.go                     # JSONL file implementation
│   │   ├── entry.go                          # Entry types (Message, SessionHeader, etc.)
│   │   └── tree.go                           # Tree navigation (children, ancestors, branch)
│   ├── skills/               ★ Phase 8
│   │   ├── skill.go                          # Skill struct, frontmatter parsing
│   │   └── loader.go                         # SkillLoader: discovery + progressive disclosure
│   ├── prompts/              ★ Phase 8
│   │   ├── template.go                       # Template struct, positional args
│   │   └── loader.go                         # TemplateLoader: discovery + expansion
│   ├── context/              ★ Phase 8
│   │   └── discovery.go                      # ContextFileLoader: AGENTS.md/CLAUDE.md walk
│   ├── extension/            ★ Phase 5
│   │   ├── types.go                          # ExtensionType, ExtensionCapabilities
│   │   ├── manager.go                        # ExtensionManager: lifecycle orchestration
│   │   ├── client.go                         # JSONL protocol client (stdin/stdout)
│   │   └── watcher.go                        # fsnotify hot reload
│   └── tools/
│       ├── types.go                          # existing ToolDefinition
│       ├── registry.go                       # existing ToolRegistry
│       └── ...
├── xor-cli/                                   # CLI layer
│   ├── main.go                               # orchestrates full lifecycle
│   ├── flags.go
│   ├── config.go
│   ├── config_loader.go
│   └── commands/            ★ Phase 3 CLI
│       ├── resume.go                         # /resume, --resume flag
│       ├── session_cmds.go                   # /session, /tree, /fork, /name
│       └── new.go                            # --new flag
├── xor-extension/           ★ Phase 5 (separate module)
│   ├── go.mod                                # separate module with fewer deps
│   └── sdk/
│       ├── serve.go                          # Serve() — main entry for extensions
│       ├── extension.go                      # Extension struct (Tools, Hooks, Name)
│       ├── context.go                        # Context injected into tool/hook handlers
│       ├── protocol.go                       # JSONL protocol types & parser
│       └── result.go                         # TextResult, ErrorResult, JSONResult
└── xor-sdk/                  ★ Phase 5 (separate module)
    ├── go.mod                                # imports xor-agent, xor-llm
    └── go/
        ├── agent.go                          # NewAgent, Prompt, RegisterTool, Close
        ├── stream.go                         # Stream type for response events
        ├── session.go                        # Session handle (read-only)
        ├── tool.go                           # ToolDefinition (mirror of xor-agent/tools)
        ├── hook.go                           # Hook registration types
        ├── option.go                         # Functional options (WithModel, WithTools, etc.)
        └── adapter/
            └── extension_client.go           # Adapter: loads extension subprocess tools into SDK agent
```

### Workspace Update

```go
// go.work — add two new modules
go 1.23

use (
    ./xor-agent
    ./xor-cli
    ./xor-llm
    ./xor-extension        // ★ NEW
    ./xor-sdk/go           // ★ NEW
)
```

---

## Phase 3: Session Storage

### SessionStore Interface

```go
package session

import (
    "context"
    "time"
)

// SessionID is a UUID string identifying a session.
type SessionID string

// SessionSummary is a lightweight descriptor for listing sessions.
type SessionSummary struct {
    ID        SessionID   `json:"id"`
    ParentID  SessionID   `json:"parentId,omitempty"`
    Name      string      `json:"name,omitempty"`
    Cwd       string      `json:"cwd"`
    CreatedAt time.Time   `json:"createdAt"`
    UpdatedAt time.Time   `json:"updatedAt"`
    MessageCount int      `json:"messageCount"`
}

// SessionStore persists session data.
// Implementations: FileSessionStore (JSONL), MemSessionStore (testing).
type SessionStore interface {
    // Create creates a new session, optionally branching from a parent.
    Create(ctx context.Context, cwd string, parentID SessionID) (*Session, error)

    // Open loads an existing session by ID.
    Open(ctx context.Context, id SessionID) (*Session, error)

    // Save persists all session entries to storage.
    Save(ctx context.Context, s *Session) error

    // List returns sessions for a given working directory, newest first.
    List(ctx context.Context, cwd string) ([]SessionSummary, error)

    // Find searches sessions across all directories.
    // Supports filtering by name substring, date range, ID prefix.
    Find(ctx context.Context, filter SessionFilter) ([]SessionSummary, error)

    // Delete removes a session and its files.
    Delete(ctx context.Context, id SessionID) error

    // Recent returns the most recent session globally (for auto-resume).
    Recent(ctx context.Context) (*SessionSummary, error)
}

// SessionFilter carries optional search criteria for Find().
type SessionFilter struct {
    NamePrefix  string
    IDPrefix    string
    Cwd         string
    Since       time.Time
    Until       time.Time
    Limit       int
}
```

### Session Struct

```go
// Session holds the in-memory representation of a conversation.
type Session struct {
    ID        SessionID        `json:"id"`
    Version   int              `json:"version"`     // schema version
    ParentID  SessionID        `json:"parentId,omitempty"`
    CreatedAt time.Time        `json:"createdAt"`
    UpdatedAt time.Time        `json:"updatedAt"`
    Cwd       string           `json:"cwd"`
    Name      string           `json:"name,omitempty"`
    Entries   []Entry          `json:"entries"`
    LeafID    string           `json:"leafId"`       // last message ID in current branch
    Metadata  map[string]any   `json:"metadata,omitempty"`
}

// NewSession creates a fresh session with a new UUID.
func NewSession(cwd string, parentID SessionID) *Session { ... }
```

### Entry Types (JSONL lines)

```go
// Entry is one JSONL line in the session file.
// Each entry has a type discriminator and a timestamp.
type Entry struct {
    Type      EntryType   `json:"type"`
    ID        string      `json:"id"`
    ParentID  string      `json:"parentId,omitempty"`
    Timestamp time.Time   `json:"timestamp"`
    Data      json.RawMessage `json:"data,omitempty"`
}

type EntryType string

const (
    EntrySessionHeader       EntryType = "session"
    EntryMessage             EntryType = "message"
    EntryModelChange         EntryType = "model_change"
    EntryThinkingChange      EntryType = "thinking_change"
    EntryCompaction          EntryType = "compaction"
    EntryBranchSummary       EntryType = "branch_summary"
    EntrySessionInfo         EntryType = "session_info"
)

// Helper constructors for common entry types.
func SessionHeaderEntry(session *Session) Entry { ... }
func MessageEntry(id string, parentID string, msg xorllm.Message) Entry { ... }
func ModelChangeEntry(id string, oldModel, newModel string) Entry { ... }
```

### JSONL File Format

```
~/.xor/sessions/
├── <encoded-cwd-1>/
│   ├── <session-id-a>.jsonl       # session A in this directory
│   ├── <session-id-b>.jsonl       # session B (branch from A)
│   └── index.json                 # (optional) directory-level index cache
└── <encoded-cwd-2>/
    └── <session-id-c>.jsonl
```

**Encoding**: CWD is hashed via a URL-safe Base64 of SHA-256 to avoid filesystem issues with special characters.

**JSONL format** (one JSON object per line):

```jsonl
{"type":"session","id":"uuid-v7","version":1,"timestamp":"2026-06-04T12:00:00Z","cwd":"/home/user/project"}
{"type":"message","id":"m1","parentId":null,"timestamp":"2026-06-04T12:00:01Z","data":{"role":"user","content":"hello"}}
{"type":"message","id":"m2","parentId":"m1","timestamp":"2026-06-04T12:00:10Z","data":{"role":"assistant","content":"hi there"}}
{"type":"message","id":"m3","parentId":"m2","timestamp":"2026-06-04T12:00:11Z","data":{"role":"user","content":"what is 2+2?"}}
```

**Session directory layout** (alternative, more flexible than flat files):

Each session gets its own directory containing:
- `session.jsonl` — the entry log
- `branch.json` — (optional) branch metadata for tree display

### Tree Navigation

```go
// package session/tree.go

// Node wraps an entry with its tree position.
type Node struct {
    Entry    Entry
    Children []*Node
    Depth    int
}

// TreeBuilder constructs a tree from a flat list of entries.
type TreeBuilder struct {
    entries []Entry
}

func NewTreeBuilder(entries []Entry) *TreeBuilder { ... }

// Build returns the root node of the entry tree.
// Messages with null parentId become roots.
func (tb *TreeBuilder) Build() []*Node { ... }

// Branch returns all entries from root to the given entry ID (inclusive).
func (tb *TreeBuilder) Branch(entryID string) []Entry { ... }

// Ancestors returns entries from root to the given entry ID (exclusive of entry).
func (tb *TreeBuilder) Ancestors(entryID string) []Entry { ... }

// Children returns the direct children of an entry.
func (tb *TreeBuilder) Children(entryID string) []Entry { ... }

// AbandonedBranches returns branches that don't end at the current leaf.
// These are candidates for compaction summarization.
func (tb *TreeBuilder) AbandonedBranches() [][]Entry { ... }
```

### FileSessionStore Implementation

```go
type FileSessionStore struct {
    baseDir string   // ~/.xor/sessions (from config)
}

func NewFileSessionStore(baseDir string) *FileSessionStore { ... }

// sessionPath returns the full path for a session ID.
func (s *FileSessionStore) sessionPath(id SessionID) string { ... }

// dirForCwd returns the directory path for a given cwd hash.
func (s *FileSessionStore) dirForCwd(cwd string) string { ... }

// encodeCwd produces a safe directory name from a working directory path.
func encodeCwd(cwd string) string {
    h := sha256.Sum256([]byte(cwd))
    return strings.TrimRight(base64.URLEncoding.EncodeToString(h[:12]), "=")
}
```

**Read path**: `Open()` → open file → `bufio.Scanner` → decode each JSON line → build `Session.Entries`.

**Write path**: `Save()` → truncate file → write all entries as JSONL.

**Append optimization**: `AppendEntry()` appends one line without rewriting the whole file (for interactive speed).

### Integration with xor-cli

```go
// xor-cli/main.go additions

type CLIFlags struct {
    // ... existing flags ...

    // Session control
    Resume    bool   // --resume: open most recent session for this cwd
    New       bool   // --new: force create a new session (don't resume)
    SessionID string // --session: load a specific session by ID

    // 🧵 Phase 3 additions
    ListSessions bool   // --list-sessions: list all sessions for this cwd
    SessionTree  bool   // --tree: show session tree
    ForkAt       string // --fork-at <entry-id>: fork from a specific entry
    SessionName  string // --session-name: set session display name
}

func main() {
    // ... existing logic ...

    // Phase 3: Session lifecycle
    var sess *session.Session

    // 1. Open or create session
    store := session.NewFileSessionStore(cfg.Session.Dir)

    switch {
    case flags.SessionID != "":
        sess, _ = store.Open(ctx, session.SessionID(flags.SessionID))
    case flags.New || !cfg.Session.AutoSave:
        sess = session.NewSession(cwd, "")  // fresh
    case flags.Resume || cfg.Session.AutoSave:
        summary, err := store.Recent(ctx)
        if err == nil {
            sess, _ = store.Open(ctx, summary.ID)
        }
    }

    if sess == nil {
        sess = session.NewSession(cwd, "")
    }

    // 2. Record user message in session
    sess.AppendEntry(session.MessageEntry(...))

    // 3. After response, record assistant message
    sess.AppendEntry(session.MessageEntry(...))

    // 4. Auto-save on exit
    if cfg.Session.AutoSave {
        store.Save(ctx, sess)
    }
}
```

### Session CLI Commands (Interactive Mode)

```go
// Commands registered in the interactive agent loop (future phase).

// /session — show current session info
func cmdSession(sess *session.Session) string {
    return fmt.Sprintf("Session %s\nName: %s\nMessages: %d\nCreated: %s",
        sess.ID, sess.Name, len(sess.Entries), sess.CreatedAt)
}

// /tree — visualize the session branch tree
func cmdTree(sess *session.Session) string { ... }

// /resume — list and pick recent sessions
func cmdResume(store session.SessionStore, cwd string) (session.SessionID, error) { ... }

// /fork <entry-id> — create a new session branching from an old entry
func cmdFork(store session.SessionStore, sess *session.Session, entryID string) (*session.Session, error) { ... }

// /name <new-name> — set session display name
func cmdSetName(sess *session.Session, name string) { ... }
```

### Session & Agent Integration

```go
// In agent.go: Agent holds a reference to a Session

type Agent struct {
    provider xorllm.Provider
    model    string
    cfg      AgentConfig

    messages []xorllm.Message
    state    AgentState
    registry *tools.ToolRegistry

    session  *session.Session    // ★ NEW: active session
    store    session.SessionStore // ★ NEW: for auto-save

    mu sync.Mutex
}

// NewAgent now optionally accepts a session.
func NewAgent(config AgentConfig, opts ...AgentOption) *Agent {
    // ...
}
```

---

## Phase 8: Skills, Prompts & Context Files

### Skill System

```go
package skills

// Skill represents a loaded skill from a SKILL.md file.
// The full content is loaded lazily (progressive disclosure).
type Skill struct {
    // Name from frontmatter (kebab-case, 1-64 chars).
    Name string `yaml:"name"`

    // Description from frontmatter (max 1024 chars).
    Description string `yaml:"description"`

    // Dir is the absolute path to the skill's directory.
    Dir string

    // Frontmatter holds all YAML frontmatter fields as a map.
    Frontmatter map[string]any

    // content is the full SKILL.md text, loaded on first access.
    content string
    loaded  bool
}

// Content returns the full SKILL.md text. Loads from disk on first call.
func (s *Skill) Content() (string, error) {
    if !s.loaded {
        data, err := os.ReadFile(filepath.Join(s.Dir, "SKILL.md"))
        if err != nil {
            return "", err
        }
        s.content = string(data)
        s.loaded = true
    }
    return s.content, nil
}
```

### SkillLoader

```go
// SkillLoader discovers SKILL.md files from configured directories.
// It implements progressive disclosure: descriptions are available immediately,
// full content is loaded on demand (when the agent invokes /skill:name).
type SkillLoader struct {
    // Search dirs, populated from config + defaults.
    dirs []string
}

// NewSkillLoader creates a loader with standard discovery paths.
// Order: ~/.xor/skills/ → ~/.agents/skills/ → project .agents/skills/ → project .xor/skills/
func NewSkillLoader(projectDir string) *SkillLoader {
    home, _ := os.UserHomeDir()
    dirs := []string{
        filepath.Join(home, ".xor", "skills"),
        filepath.Join(home, ".agents", "skills"),
        filepath.Join(projectDir, ".agents", "skills"),
        filepath.Join(projectDir, ".xor", "skills"),
    }
    return &SkillLoader{dirs: dirs}
}

// LoadAll scans all discovery directories for SKILL.md files.
// Returns skills sorted by name. Errors are logged and skipped per-directory.
func (l *SkillLoader) LoadAll() ([]Skill, error) {
    var skills []Skill
    seen := make(map[string]bool) // dedup by name across dirs

    for _, dir := range l.dirs {
        if err := l.scanDir(dir, &skills, seen); err != nil {
            continue // skip unavailable dirs
        }
    }

    sort.Slice(skills, func(i, j int) bool {
        return skills[i].Name < skills[j].Name
    })
    return skills, nil
}

func (l *SkillLoader) scanDir(dir string, skills *[]Skill, seen map[string]bool) error {
    entries, err := os.ReadDir(dir)
    if err != nil {
        return err
    }
    for _, e := range entries {
        if !e.IsDir() {
            continue
        }
        skillDir := filepath.Join(dir, e.Name())
        skill, err := l.loadSkill(skillDir)
        if err != nil {
            continue // skip invalid skills
        }
        if seen[skill.Name] {
            continue // project skills override global
        }
        seen[skill.Name] = true
        *skills = append(*skills, *skill)
    }
    return nil
}

// loadSkill reads and parses a single SKILL.md directory.
func (l *SkillLoader) loadSkill(dir string) (*Skill, error) {
    path := filepath.Join(dir, "SKILL.md")
    data, err := os.ReadFile(path)
    if err != nil {
        return nil, err
    }

    // Parse YAML frontmatter between --- markers.
    fm, body, err := parseFrontmatter(string(data))
    if err != nil {
        return nil, err
    }

    name, _ := fm["name"].(string)
    desc, _ := fm["description"].(string)

    if name == "" || desc == "" {
        return nil, fmt.Errorf("skill %s: missing name or description", dir)
    }

    return &Skill{
        Name:        name,
        Description: desc,
        Dir:         dir,
        Frontmatter: fm,
        content:     body,
        loaded:      true,
    }, nil
}

// Find looks up a skill by name across all discovery dirs.
func (l *SkillLoader) Find(name string) (*Skill, error) {
    all, _ := l.LoadAll() // in practice cached
    for _, s := range all {
        if s.Name == name {
            return &s, nil
        }
    }
    return nil, fmt.Errorf("skill %q not found", name)
}
```

### Progressive Disclosure in Agent

```go
// In agent.go — buildSystemPrompt enhancement

func (a *Agent) buildSystemPrompt() string {
    prompt := a.defaultSystemPrompt()

    // Inject tool descriptions (existing)
    if a.registry != nil && a.registry.Size() > 0 {
        prompt += "\n\nYou have access to the following tools:\n"
        for _, td := range a.registry.List() {
            prompt += fmt.Sprintf("- %s: %s\n", td.Name, td.Description)
        }
    }

    // ★ NEW: Inject skill descriptions (progressive disclosure)
    if a.skillLoader != nil {
        skills, err := a.skillLoader.LoadAll()
        if err == nil && len(skills) > 0 {
            prompt += "\n\n## Available Skills\n"
            prompt += "You can use these skills by reading their full content:\n"
            prompt += `When a task matches a skill, read the full SKILL.md via read("%s/SKILL.md").` + "\n\n"
            for _, s := range skills {
                prompt += fmt.Sprintf("- **%s**: %s\n", s.Name, s.Description)
            }
        }
    }

    // ★ NEW: Inject context file content
    if a.contextLoader != nil {
        for _, cf := range a.contextLoader.LoadAll() {
            prompt += fmt.Sprintf("\n\n---\n### %s\n%s", cf.Name, cf.Content)
        }
    }

    return prompt
}
```

### Prompt Templates

```go
package prompts

// Template is a parsed prompt template from a .md file.
type Template struct {
    Name    string // filename without extension
    Content string // raw content with $1, $2, ... $@ placeholders
}

// TemplateLoader discovers and expands prompt templates.
type TemplateLoader struct {
    dirs []string
}

func NewTemplateLoader(projectDir string) *TemplateLoader {
    home, _ := os.UserHomeDir()
    return &TemplateLoader{
        dirs: []string{
            filepath.Join(home, ".xor", "prompts"),
            filepath.Join(projectDir, ".xor", "prompts"),
        },
    }
}

// List returns all discovered template names (no content loaded).
func (l *TemplateLoader) List() ([]string, error) { ... }

// Expand replaces positional args in a template.
// $1, $2, ... $9 map to args[0], args[1], ...
// $@ is replaced by the concatenation of all args joined by spaces.
// $$ is an escaped literal $.
//
// Example:
//   Template: "Translate $1 from $2 to $3"
//   Expand("translate", "hello", "English", "French")
//   → "Translate hello from English to French"
func (l *TemplateLoader) Expand(name string, args ...string) (string, error) {
    tpl, err := l.load(name)
    if err != nil {
        return "", err
    }
    return l.expandContent(tpl.Content, args), nil
}

func (l *TemplateLoader) expandContent(content string, args []string) string {
    result := content
    // $1, $2, ..., $9
    for i, arg := range args {
        if i >= 9 {
            break
        }
        placeholder := fmt.Sprintf("$%d", i+1)
        result = strings.ReplaceAll(result, placeholder, arg)
    }
    // $@ — all args joined by space
    result = strings.ReplaceAll(result, "$@", strings.Join(args, " "))
    // $$ → $
    result = strings.ReplaceAll(result, "$$", "$")
    return result
}
```

Template files are markdown files in `~/.xor/prompts/` or `.xor/prompts/`:

```
~/.xor/prompts/
├── translate.md       # "Translate $1 from $2 to $3"
├── summarize.md       # "Summarize: $@"
└── review.md          # "Code review this:\n\n$@"
```

### Context File Discovery

```go
package context

// ContextFile represents a discovered context file (AGENTS.md or CLAUDE.md).
type ContextFile struct {
    Name    string // "AGENTS.md" or "CLAUDE.md"
    Path    string
    Content string
}

// ContextFileLoader walks up the directory tree looking for context files.
type ContextFileLoader struct {
    startDir string // typically process cwd
    maxDepth int
}

func NewContextFileLoader(startDir string) *ContextFileLoader {
    return &ContextFileLoader{startDir: startDir, maxDepth: 5}
}

// LoadAll walks up from startDir collecting context files.
// Stops at the first directory that has no context files (doesn't go higher).
func (l *ContextFileLoader) LoadAll() []ContextFile {
    var files []ContextFile
    dir := l.startDir

    for i := 0; i < l.maxDepth; i++ {
        found := false

        for _, name := range []string{"AGENTS.md", "CLAUDE.md", ".claude/AGENTS.md"} {
            path := filepath.Join(dir, name)
            if data, err := os.ReadFile(path); err == nil {
                files = append(files, ContextFile{
                    Name:    name,
                    Path:    path,
                    Content: string(data),
                })
                found = true
            }
        }

        if !found {
            break // stop at first directory with no context files
        }

        // Move up — but also stop if we found CLAUDE.md (project root marker)
        if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
            break // don't go above git root
        }

        parent := filepath.Dir(dir)
        if parent == dir {
            break // filesystem root
        }
        dir = parent
    }

    return files
}
```

### Integration: System Prompt Builder

The `buildSystemPrompt()` method in the Agent assembles contributions from all sources:

```
1. Default/configured system prompt
2. Tool descriptions (existing)
3. Skill descriptions (Phase 8) — name + description only
4. Context files (Phase 8) — AGENTS.md, CLAUDE.md content
5. Session info (Phase 3) — current session ID, branch context
```

```go
// In agent.go

type Agent struct {
    // ... existing fields ...
    skillLoader   *skills.SkillLoader     // ★ Phase 8
    templateLoader *prompts.TemplateLoader // ★ Phase 8
    contextLoader *context.ContextFileLoader // ★ Phase 8
    session       *session.Session        // ★ Phase 3
}

func (a *Agent) buildSystemPrompt() string {
    var parts []string

    // 1. Base prompt
    parts = append(parts, a.defaultSystemPrompt())

    // 2. Tool descriptions (existing)
    if a.registry != nil && a.registry.Size() > 0 {
        var toolLines []string
        for _, td := range a.registry.List() {
            toolLines = append(toolLines, fmt.Sprintf("- %s: %s", td.Name, td.Description))
        }
        parts = append(parts, "## Tools\n"+strings.Join(toolLines, "\n"))
    }

    // 3. Skill descriptions (progressive disclosure)
    if a.skillLoader != nil {
        skills, _ := a.skillLoader.LoadAll()
        if len(skills) > 0 {
            var skillLines []string
            for _, s := range skills {
                skillLines = append(skillLines, fmt.Sprintf("- **%s**: %s", s.Name, s.Description))
            }
            if len(skillLines) > 0 {
                parts = append(parts, "## Skills\n"+strings.Join(skillLines, "\n"))
            }
        }
    }

    // 4. Context files (AGENTS.md / CLAUDE.md)
    if a.contextLoader != nil {
        for _, cf := range a.contextLoader.LoadAll() {
            parts = append(parts, fmt.Sprintf("## %s\n%s", cf.Name, cf.Content))
        }
    }

    // 5. Session context
    if a.session != nil {
        parts = append(parts, fmt.Sprintf("## Session\nSession: %s\nBranch: %s",
            a.session.Name, a.session.LeafID))
    }

    return strings.Join(parts, "\n\n")
}
```

### Config Integration

```yaml
# ~/.xor/config.yaml additions for Phase 8
skills:
  dirs:
    - ~/.xor/skills
    - ~/.agents/skills
  injectDescriptions: true

prompts:
  dirs:
    - ~/.xor/prompts

context:
  enabled: true
  maxDepth: 5
```

---

## Phase 5: Extension System & Go SDK

### Core Principle

Extensions are **Go programs** compiled to native binaries, communicating with xor-agent via **JSONL over stdin/stdout**. In development mode, xor compiles them from source; in ship mode, they're embedded in the binary.

### Extension Types

```go
package extension

// ExtensionType describes what kind of extension this is.
type ExtensionType string

const (
    ExtTypeTool    ExtensionType = "tool"     // Registers LLM-callable tools
    ExtTypeHook    ExtensionType = "hook"     // Listens to lifecycle events
    ExtTypeSandbox ExtensionType = "sandbox"  // Provides sandbox provider
    ExtTypeCommand ExtensionType = "command"  // Registers /slash commands
)

// ExtensionCapabilities describes what an extension provides.
type ExtensionCapabilities struct {
    Tools   []ToolInfo   `json:"tools"`   // Tool names and schemas
    Hooks   []HookInfo   `json:"hooks"`   // Event types
    Commands []CommandInfo `json:"commands"` // /command handlers
}

type ToolInfo struct {
    Name        string `json:"name"`
    Description string `json:"description"`
    Schema      map[string]any `json:"schema"`
}

type HookInfo struct {
    Event string `json:"event"` // "before_tool", "after_tool", "session_start", etc.
}

type CommandInfo struct {
    Name        string `json:"name"`
    Description string `json:"description"`
}
```

### Extension Lifecycle

```
┌─────┐     ┌──────────┐     ┌───────┐     ┌──────────┐
│LOAD │────→│  INIT    │────→│ READY │────→│ SHUTDOWN │
└─────┘     └──────────┘     └───────┘     └──────────┘
   │            │               │
   │            │               ├ → tools/call
   │            │               └ → hook/event
   │            │
   │            └── on fail → ERROR → retry or abandon
   │
   └── compiled from source on first load
```

- **LOAD**: State machine begins. If binary not compiled, compile it.
- **INIT**: Spawn subprocess, send `initialize`, receive capabilities.
- **READY**: Extension is operational. Call tools, fire hooks.
- **SHUTDOWN**: Send `shutdown`, wait for graceful exit, SIGKILL after timeout.

### ExtensionManager

```go
package extension

import "context"

// ManagedExtension tracks a running extension subprocess.
type ManagedExtension struct {
    Name         string
    Type         ExtensionType
    Capabilities ExtensionCapabilities
    SourceDir    string               // Path to Go source
    BinaryPath   string               // Path to compiled binary
    Cmd          *exec.Cmd
    Client       *JSONLClient         // stdin/stdout protocol client
    Config       map[string]any       // From profile
    State        ExtensionState
    StartedAt    time.Time
    Health       HealthStatus
}

type ExtensionState int

const (
    ExtStateLoading   ExtensionState = iota
    ExtStateReady
    ExtStateError
    ExtStateShutdown
)

type HealthStatus struct {
    LastPing    time.Time
    FailedCalls int
    Status      string // "healthy", "degraded", "dead"
}

// ExtensionManager orchestrates all extension subprocesses.
type ExtensionManager struct {
    extensions map[string]*ManagedExtension
    dirs       []string  // discovery directories
    watcher    *fsnotify.Watcher
    mu         sync.RWMutex

    // config
    autoReload bool
    buildCache string // ~/.xor/cache/extensions/
}

// NewExtensionManager creates a manager with standard discovery paths.
func NewExtensionManager(opts ...ManagerOption) *ExtensionManager { ... }

// Discover scans extension directories for main.go + go.mod.
// Returns a list of discovered extension descriptors.
func (m *ExtensionManager) Discover() ([]ExtensionDescriptor, error) { ... }

// StartAll compiles and starts all discovered extensions.
// Returns immediately; extensions start asynchronously.
func (m *ExtensionManager) StartAll(ctx context.Context) error { ... }

// Start compiles and starts a single extension by name.
func (m *ExtensionManager) Start(ctx context.Context, name string) error { ... }

// Get returns a running extension by name. Returns nil if not found/started.
func (m *ExtensionManager) Get(name string) *ManagedExtension { ... }

// Shutdown gracefully stops all extensions (SIGTERM → 5s → SIGKILL).
func (m *ExtensionManager) Shutdown() error { ... }

// Reload recompiles and restarts a single extension.
// If compilation fails, the old binary keeps running.
func (m *ExtensionManager) Reload(name string) error { ... }

// Watch enables fsnotify-based hot reload on all source directories.
func (m *ExtensionManager) Watch(ctx context.Context) error { ... }
```

### JSONL Protocol Client

```go
package extension

// JSONLClient manages the stdin/stdout JSONL protocol with an extension subprocess.
type JSONLClient struct {
    stdin  io.WriteCloser
    stdout io.ReadCloser
    reader *bufio.Scanner
    pending map[string]chan<- json.RawMessage
    mu     sync.Mutex
    idSeq  int64
    cmd    *exec.Cmd
}

// NewJSONLClient wraps an os/exec.Cmd's stdin/stdout pipes.
func NewJSONLClient(cmd *exec.Cmd) (*JSONLClient, error) { ... }

// Initialize sends the handshake and receives capabilities.
func (c *JSONLClient) Initialize(ctx context.Context, config map[string]any) (*ExtensionCapabilities, error) {
    req := NewRequest("initialize", map[string]any{
        "protocolVersion": "2026-06-02",
        "config":          config,
    })
    resp, err := c.send(ctx, req)
    if err != nil {
        return nil, err
    }
    var caps ExtensionCapabilities
    json.Unmarshal(resp, &caps)
    return &caps, nil
}

// CallTool sends a tool execution request and returns the result.
func (c *JSONLClient) CallTool(ctx context.Context, name string, args map[string]any) (*ToolResult, error) {
    req := NewRequest("tools/call", map[string]any{
        "name":      name,
        "arguments": args,
    })
    resp, err := c.send(ctx, req)
    if err != nil {
        return nil, err
    }
    var result ToolResult
    json.Unmarshal(resp, &result)
    return &result, nil
}

// SendEvent fires a hook event to the extension.
func (c *JSONLClient) SendEvent(ctx context.Context, event string, data map[string]any) error { ... }

// Shutdown sends the shutdown message and closes pipes.
func (c *JSONLClient) Shutdown(ctx context.Context) error {
    req := NewRequest("shutdown", nil)
    _, err := c.send(ctx, req)
    c.stdin.Close()
    return err
}

func (c *JSONLClient) send(ctx context.Context, req Request) (json.RawMessage, error) {
    // Generate unique request ID
    id := fmt.Sprintf("ext-%d", atomic.AddInt64(&c.idSeq, 1))
    req.ID = id

    // Marshal and write to stdin
    line, _ := json.Marshal(req)
    line = append(line, '\n')
    c.stdin.Write(line)

    // Await response on pending channel
    ch := make(chan json.RawMessage, 1)
    c.mu.Lock()
    c.pending[id] = ch
    c.mu.Unlock()

    select {
    case resp := <-ch:
        return resp, nil
    case <-ctx.Done():
        return nil, ctx.Err()
    }
}

// readLoop runs in a goroutine, reading JSONL from stdout and dispatching responses.
func (c *JSONLClient) readLoop() {
    for c.reader.Scan() {
        line := c.reader.Bytes()
        var msg Response
        json.Unmarshal(line, &msg)
        c.mu.Lock()
        ch, ok := c.pending[msg.ID]
        delete(c.pending, msg.ID)
        c.mu.Unlock()
        if ok {
            ch <- msg.Result
        }
    }
}
```

### Protocol Messages

```json
// Request (Agent → Extension)
{
  "id": "ext-1",
  "method": "initialize",
  "params": {
    "protocolVersion": "2026-06-02",
    "config": { "severity": "warning" }
  }
}

// Response (Extension → Agent)
{
  "id": "ext-1",
  "result": {
    "tools": [{"name": "code-review", "description": "..."}],
    "hooks": [{"event": "before_tool"}]
  }
}

// Tool call
{"id": "ext-2", "method": "tools/call", "params": {"name": "code-review", "arguments": {"path": "./main.go"}}}

// Tool result
{"id": "ext-2", "result": {"content": [{"type": "text", "text": "3 issues found..."}], "isError": false}}

// Error response
{"id": "ext-2", "error": {"code": -32603, "message": "internal error", "data": {"details": "..."}}}

// Shutdown
{"id": "ext-3", "method": "shutdown"}

// Notification (no response expected — extension → agent)
{"method": "notify/progress", "params": {"name": "code-review", "progress": 50, "message": "analyzing..."}}
```

### Extension Discovery

```
~/.xor/extensions/
├── code-review/
│   ├── go.mod
│   ├── go.sum
│   └── main.go
└── vuln-scan/
    ├── go.mod
    ├── go.sum
    └── main.go
```

```go
// ExtensionDescriptor describes a discovered (but not yet compiled) extension.
type ExtensionDescriptor struct {
    Name      string
    SourceDir string
    GoMod     string  // module path from go.mod
}

func (m *ExtensionManager) Discover() ([]ExtensionDescriptor, error) {
    var descriptors []ExtensionDescriptor

    for _, dir := range m.dirs {
        entries, err := os.ReadDir(dir)
        if err != nil {
            continue
        }
        for _, e := range entries {
            if !e.IsDir() {
                continue
            }
            extDir := filepath.Join(dir, e.Name())

            // Must have go.mod + main.go (or at least one .go file)
            if !hasFile(extDir, "go.mod") {
                continue
            }
            if !hasGoFile(extDir) {
                continue
            }

            modulePath := readGoModulePath(extDir)
            descriptors = append(descriptors, ExtensionDescriptor{
                Name:      e.Name(),
                SourceDir: extDir,
                GoMod:     modulePath,
            })
        }
    }

    return descriptors, nil
}
```

### Compilation & Build Cache

```go
// Build compiles an extension and returns the binary path.
func (m *ExtensionManager) Build(desc ExtensionDescriptor) (string, error) {
    cacheDir := filepath.Join(m.buildCache, desc.Name)
    os.MkdirAll(cacheDir, 0755)

    binaryPath := filepath.Join(cacheDir, desc.Name)

    cmd := exec.Command("go", "build", "-o", binaryPath, ".")
    cmd.Dir = desc.SourceDir
    cmd.Stdout = os.Stderr // show compile output
    cmd.Stderr = os.Stderr

    if err := cmd.Run(); err != nil {
        return "", fmt.Errorf("compile %s: %w", desc.Name, err)
    }

    return binaryPath, nil
}

// buildCache tracks source modification times for incremental rebuild.
type buildCache struct {
    binaryPath string
    modTime    map[string]time.Time // file → modtime at last build
}

func (m *ExtensionManager) needsRebuild(desc ExtensionDescriptor, cache *buildCache) bool {
    // Returns true if any .go file or go.mod in the source dir has been
    // modified since the last build.
    entries, _ := filepath.Glob(filepath.Join(desc.SourceDir, "*.go"))
    entries = append(entries, filepath.Join(desc.SourceDir, "go.mod"))
    for _, path := range entries {
        info, err := os.Stat(path)
        if err != nil {
            return true
        }
        lastMod, ok := cache.modTime[path]
        if !ok || info.ModTime().After(lastMod) {
            return true
        }
    }
    return false
}
```

### Hot Reload (fsnotify)

```go
// Watch starts file watchers on all extension source directories.
// When a .go or go.mod changes, the extension is recompiled and restarted.
func (m *ExtensionManager) Watch(ctx context.Context) error {
    watcher, err := fsnotify.NewWatcher()
    if err != nil {
        return err
    }
    m.watcher = watcher

    // Add all extension source directories
    for name, ext := range m.extensions {
        watcher.Add(ext.SourceDir)

        // Also watch subdirectory tree for nested .go files
        filepath.Walk(ext.SourceDir, func(path string, info os.FileInfo, err error) error {
            if err == nil && info.IsDir() {
                watcher.Add(path)
            }
            return nil
        })
    }

    go func() {
        for {
            select {
            case event, ok := <-watcher.Events:
                if !ok {
                    return
                }
                if !isGoOrModFile(event.Name) {
                    continue
                }
                if event.Op&(fsnotify.Create|fsnotify.Write) == 0 {
                    continue
                }

                // Determine which extension this file belongs to
                name := m.extNameForPath(event.Name)
                if name == "" {
                    continue
                }

                log.Printf("[xor] extension %s: file changed, hot reloading...", name)
                if err := m.Reload(name); err != nil {
                    log.Printf("[xor] extension %s: hot reload failed: %v", name, err)
                }

            case err, ok := <-watcher.Errors:
                if !ok {
                    return
                }
                log.Printf("[xor] extension watcher error: %v", err)
            }
        }
    }()

    return nil
}

func isGoOrModFile(path string) bool {
    return strings.HasSuffix(path, ".go") || strings.HasSuffix(path, ".mod")
}
```

### Extension SDK (`xor-extension/sdk`)

```go
package extension

import (
    "context"
    "encoding/json"
    "os"
)

// Extension is the declarative definition of an extension.
type Extension struct {
    Name        string
    Description string
    Tools       []Tool
    Hooks       []Hook
    OnShutdown  func(ctx context.Context) error
}

// Tool is a tool this extension provides to the LLM.
type Tool struct {
    Name        string
    Description string
    Schema      map[string]any  // JSON Schema
    Execute     func(ctx Context, params map[string]any) (*Result, error)
}

// Hook responds to agent lifecycle events.
type Hook struct {
    Event   string
    Handler func(ctx Context, event EventData) error
}

// Context provides capabilities to tool/hook handlers.
type Context struct {
    // Config returns the extension configuration from the profile.
    Config() map[string]any

    // Exec runs a shell command (respecting sandbox settings).
    Exec(command string, opts ...ExecOption) (string, error)

    // ReadFile reads a file from the host filesystem.
    ReadFile(path string) (string, error)

    // WriteFile writes to the host filesystem.
    WriteFile(path string, content string) error

    // Fetch makes an HTTP request (subject to network policy).
    Fetch(url string, opts ...FetchOption) (*Response, error)

    // Getenv reads an environment variable.
    Getenv(key string) string

    // Log writes to the agent's verbose log.
    Log(format string, args ...any)

    // Progress reports progress for long-running operations.
    Progress(percent int, message string)
}

// Result is a tool execution result.
type Result struct {
    Content []ContentPart `json:"content"`
    IsError bool          `json:"isError"`
}

type ContentPart struct {
    Type string `json:"type"` // "text", "json", "error"
    Text string `json:"text,omitempty"`
}

// Utility constructors
func TextResult(text string) *Result { ... }
func JSONResult(data any) *Result { ... }
func ErrorResult(err error) *Result { ... }

// Serve is the main entry point. It reads JSONL from stdin, dispatches
// to the registered tools/hooks, and writes responses to stdout.
// It blocks until stdin is closed or a shutdown request is received.
//
// Usage in main.go:
//
//   func main() {
//       extension.Serve(&extension.Extension{
//           Name: "code-review",
//           Tools: []extension.Tool{...},
//       })
//   }
func Serve(ext *Extension) {
    s := &server{ext: ext}
    s.run(os.Stdin, os.Stdout)
}
```

### Server Internals

```go
type server struct {
    ext *Extension
}

func (s *server) run(stdin io.Reader, stdout io.Writer) {
    scanner := bufio.NewScanner(stdin)
    encoder := json.NewEncoder(stdout)

    for scanner.Scan() {
        line := scanner.Bytes()
        var req Request
        if err := json.Unmarshal(line, &req); err != nil {
            continue
        }

        switch req.Method {
        case "initialize":
            s.handleInitialize(req, encoder)

        case "tools/call":
            s.handleToolCall(req, encoder)

        case "hook/event":
            s.handleHookEvent(req, encoder)

        case "shutdown":
            s.handleShutdown(req, encoder)
            return
        }
    }
}

func (s *server) handleInitialize(req Request, enc *json.Encoder) {
    ext := s.ext
    caps := ExtensionCapabilities{}

    for _, t := range ext.Tools {
        caps.Tools = append(caps.Tools, ToolInfo{
            Name:        t.Name,
            Description: t.Description,
            Schema:      t.Schema,
        })
    }

    for _, h := range ext.Hooks {
        caps.Hooks = append(caps.Hooks, HookInfo{Event: h.Event})
    }

    enc.Encode(Response{ID: req.ID, Result: caps})
}

func (s *server) handleToolCall(req Request, enc *json.Encoder) {
    var params struct {
        Name      string         `json:"name"`
        Arguments map[string]any `json:"arguments"`
    }
    json.Unmarshal(req.Params, &params)

    for _, t := range s.ext.Tools {
        if t.Name == params.Name {
            ctx := newContext(req.Params)
            result, err := t.Execute(ctx, params.Arguments)
            if err != nil {
                enc.Encode(Response{
                    ID:    req.ID,
                    Error: &ErrorInfo{Code: -32603, Message: err.Error()},
                })
                return
            }
            enc.Encode(Response{ID: req.ID, Result: result})
            return
        }
    }

    enc.Encode(Response{
        ID:    req.ID,
        Error: &ErrorInfo{Code: -32601, Message: "tool not found"},
    })
}
```

### Go Agent SDK (`xor-sdk/go`)

The Agent SDK allows Go programs to create XOR agents programmatically:

```go
package xoragent

import (
    "context"
    "io"

    xoragent "github.com/earendil-works/xor/xor-agent"
    "github.com/earendil-works/xor/xor-agent/tools"
    xorllm "github.com/earendil-works/xor/xor-llm"
)

// Agent wraps xor-agent/xoragent.Agent for SDK consumers.
type Agent struct {
    inner *xoragent.Agent
}

// NewAgent creates an Agent with the given options.
func NewAgent(opts ...Option) *Agent {
    cfg := defaultConfig()
    for _, opt := range opts {
        opt(&cfg)
    }

    inner := xoragent.NewAgent(xoragent.AgentConfig{
        Provider:     cfg.provider,
        Model:        cfg.model,
        MaxTokens:    cfg.maxTokens,
        Tools:        convertTools(cfg.tools),
        SystemPrompt: cfg.systemPrompt,
        Verbose:      cfg.verbose,
    })

    return &Agent{inner: inner}
}

// Prompt sends a user message and returns the full response.
func (a *Agent) Prompt(ctx context.Context, msg string) (string, error) {
    resp, err := a.inner.Prompt(ctx, msg)
    if err != nil {
        return "", err
    }
    return resp.Text(), nil
}

// PromptStream sends a user message and returns a stream for incremental consumption.
func (a *Agent) PromptStream(ctx context.Context, msg string) (*Stream, error) { ... }

// RegisterTool registers a tool with the agent.
func (a *Agent) RegisterTool(td ToolDefinition) {
    a.inner.RegisterTool(convertToolDef(td))
}

// OnHook registers a lifecycle hook handler.
func (a *Agent) OnHook(event string, handler func(EventData)) {
    // Hooks are stored and called during agent lifecycle.
}

// Close shuts down the agent, flushing pending work and releasing resources.
func (a *Agent) Close() error { ... }

// ----------- Stream -----------

type Stream struct {
    ch <-chan xorllm.StreamEvent
}

// Next blocks until the next event or EOF/error.
func (s *Stream) Next() (StreamEvent, error) { ... }

// Close terminates the stream.
func (s *Stream) Close() error { ... }

// ----------- Types -----------

type ToolDefinition struct {
    Name        string
    Description string
    Parameters  map[string]any  // JSON Schema
    Execute     func(ctx context.Context, args map[string]any) (any, error)
}

type StreamEvent struct {
    Type    EventType
    Text    string
    ToolCall *ToolCall
}

type EventType int

const (
    EventText     EventType = iota
    EventToolCall
    EventError
    EventDone
)

// ----------- Options -----------

type Option func(*agentConfig)

func WithModel(model string) Option { ... }
func WithSystemPrompt(prompt string) Option { ... }
func WithMaxTokens(n int) Option { ... }
func WithVerbose(v bool) Option { ... }

// WithTool registers a tool at construction time.
func WithTool(td ToolDefinition) Option { ... }

// WithProvider overrides the default provider.
func WithProvider(provider xorllm.Provider) Option { ... }

// WithSession attaches session persistence.
func WithSession(dir string) Option { ... }

// WithExtension loads a compiled extension binary and exposes its tools.
func WithExtension(binaryPath string) Option { ... }
```

### Example: SDK Consumer

```go
package main

import (
    "context"
    "fmt"
    xoragent "github.com/earendil-works/xor/xor-sdk/go"
)

func main() {
    agent := xoragent.NewAgent(
        xoragent.WithModel("claude-sonnet-4"),
        xoragent.WithSystemPrompt("You are a helpful assistant."),
    )
    defer agent.Close()

    // Register a custom tool
    agent.RegisterTool(xoragent.ToolDefinition{
        Name:        "calculator",
        Description: "Evaluate a math expression",
        Parameters: map[string]any{
            "type": "object",
            "properties": map[string]any{
                "expression": map[string]any{"type": "string"},
            },
        },
        Execute: func(ctx context.Context, args map[string]any) (any, error) {
            expr := args["expression"].(string)
            return evaluate(expr), nil
        },
    })

    // Stream a response
    stream, err := agent.PromptStream(context.Background(), "What is 2 + 2?")
    if err != nil {
        panic(err)
    }
    defer stream.Close()

    for {
        event, err := stream.Next()
        if err == io.EOF {
            break
        }
        if event.Type == xoragent.EventText {
            fmt.Print(event.Text)
        }
    }
}
```

### Extension ↔ SDK Adapter

The adapter allows the Agent SDK to consume extension-subprocess tools as if they were native:

```go
package adapter

import (
    "context"
    "os/exec"

    xorext "github.com/earendil-works/xor/xor-extension/sdk"
    "github.com/earendil-works/xor/xor-sdk/go"
)

// LoadExtensionTool loads a compiled extension binary and returns a ToolDefinition
// that calls the extension via JSONL subprocess protocol.
func LoadExtensionTool(binaryPath string) (*xoragent.ToolDefinition, error) {
    cmd := exec.Command(binaryPath)
    client, err := NewJSONLClient(cmd)
    if err != nil {
        return nil, err
    }

    caps, err := client.Initialize(context.Background(), nil)
    if err != nil {
        return nil, err
    }

    if len(caps.Tools) == 0 {
        return nil, fmt.Errorf("extension %s has no tools", binaryPath)
    }

    info := caps.Tools[0] // first tool

    return &xoragent.ToolDefinition{
        Name:        info.Name,
        Description: info.Description,
        Parameters:  info.Schema,
        Execute: func(ctx context.Context, args map[string]any) (any, error) {
            result, err := client.CallTool(ctx, info.Name, args)
            if err != nil {
                return nil, err
            }
            return result.Content, nil
        },
    }, nil
}
```

### Integration with xor-cli

```go
// xor-cli/main.go additions — Phase 5

func main() {
    // ... existing logic ...

    // Phase 5: Start extensions
    if cfg.Extensions != nil && len(cfg.Extensions) > 0 {
        extMgr := extension.NewExtensionManager(
            extension.WithBuildCache(filepath.Join(home, ".xor", "cache", "extensions")),
        )

        // Discover and start
        descriptors, _ := extMgr.Discover()
        extMgr.StartAll(ctx)

        // Register extension tools into the agent
        for _, desc := range descriptors {
            ext := extMgr.Get(desc.Name)
            if ext == nil || ext.State != extension.ExtStateReady {
                continue
            }
            for _, toolInfo := range ext.Capabilities.Tools {
                agent.RegisterTool(tools.ToolDefinition{
                    Name:        toolInfo.Name,
                    Description: toolInfo.Description,
                    Parameters:  mustSchema(toolInfo.Schema),
                    Execute:     makeExtensionExecutor(extMgr, desc.Name, toolInfo.Name),
                })
            }
        }

        // Start hot reload watcher
        if cfg.Extensions.AutoReload {
            go extMgr.Watch(ctx)
        }

        // Shutdown on exit
        defer extMgr.Shutdown()
    }
}
```

### Config Additions

```yaml
# ~/.xor/config.yaml additions for Phase 5
extensions:
  autoReload: true
  dirs:
    - ~/.xor/extensions
    - ~/.agents/extensions
  config:
    code-review:
      severity: warning
      exclude:
        - vendor/
```

---

## Integration Points Summary

### Agent startup sequence (orchestrated by xor-cli/main.go)

```
1. Parse CLI flags
2. Load config (defaults → global YAML → local YAML → CLI)
3. Resolve provider & build provider instance
4. Create SessionStore (Phase 3)
5. Open or create session (Phase 3 — resume, new, or auto)
6. Discover & start extensions (Phase 5)
7. Register extension tools into agent's ToolRegistry (Phase 5)
8. Load skills (Phase 8 — descriptions only, no full content)
9. Load prompt templates (Phase 8)
10. Walk directory tree for context files (Phase 8)
11. Build Agent with:
    - ToolRegistry (native + extension tools)
    - SkillLoader (for progressive disclosure)
    - ContextFileLoader (for AGENTS.md/CLAUDE.md)
    - Session reference (for system prompt context)
12. Call agent.Prompt()
13. Save session on response (Phase 3)
14. Shutdown extensions (Phase 5)
```

### System Prompt Assembly

| Source | When Injected | Content |
|--------|--------------|---------|
| Default/configured prompt | Always | Agent identity + rules |
| Tool descriptions (native) | Always | ToolRegistry.List() |
| Tool descriptions (extensions) | After extensions are loaded | From ExtensionCapabilities |
| Skill descriptions | Always | Name + description only |
| Context files | Always | Full AGENTS.md / CLAUDE.md content |
| Session context | Always | Session ID, branch info |

### File Format Consistency

All three phases use **JSONL** as their core serialization format:

- **Phase 3 (Session)**: JSONL for message history, parentId for tree structure
- **Phase 5 (Extensions)**: JSONL over stdin/stdout for subprocess protocol
- **Phase 8 (Skills/Prompts)**: Markdown with YAML frontmatter (SKILL.md) or positional args (.md files)

---

## Implementation Order

### Phase 3 (Session) — should be implemented first
1. `session/types.go` — Session, SessionID, Entry types
2. `session/store.go` — SessionStore interface
3. `session/store_file.go` — FileSessionStore (JSONL read/write)
4. `session/tree.go` — TreeBuilder, Branch(), Ancestors(), Children()
5. Integrate with xor-cli: session create/open/save on prompt
6. CLI flags: `--resume`, `--new`, `--session`

### Phase 5 (Extensions) — can be implemented in parallel with Phase 8
1. `extension/types.go` — Extension type enums, capabilities structs
2. `extension/client.go` — JSONLClient (stdin/stdout protocol)
3. `xor-extension/sdk/` — Serve(), Extension struct, Context
4. `extension/manager.go` — ExtensionManager (discovery, compile, lifecycle)
5. `extension/watcher.go` — fsnotify hot reload
6. Integration: register extension tools into agent
7. `xor-sdk/go/` — Agent SDK (NewAgent, Prompt, Stream, Options)

### Phase 8 (Skills/Prompts/Context) — can be implemented in parallel with Phase 5
1. `skills/skill.go` — Skill struct, frontmatter parsing
2. `skills/loader.go` — SkillLoader (directory discovery)
3. `prompts/template.go` — Template struct, Expand()
4. `prompts/loader.go` — TemplateLoader
5. `context/discovery.go` — ContextFileLoader (directory walk)
6. Integration: inject skills + context into system prompt
7. CLI: `/skill:name` command in interactive mode
