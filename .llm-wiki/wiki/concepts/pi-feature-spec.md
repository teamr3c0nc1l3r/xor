---
type: concept
status: draft
created: 2026-05-29
---

# Pi Feature Spec

**Audience:** [[caloric]] planning. This document inventories every feature, subsystem, and capability of [[pi-coding-agent]] (v0.76.0) for deciding what to port to Caloric and in what priority.

---

## 1. Agent Loop

The core runtime: receive user input → call LLM → execute tool calls → return results → repeat.

| Feature | Description | Priority | Notes |
|---------|-------------|----------|-------|
| Agent loop | Multi-turn: LLM → tool → feedback cycle | Must-have | |
| System prompt | Default + project/global override + skill injection | Must-have | |
| Context files | AGENTS.md / CLAUDE.md walking up dir tree | Must-have | |
| Tool injection | Built-in tool defs in system prompt | Must-have | |
| Turn tracking | Track user→assistant→tool→assistant cycles | Must-have | |

---

## 2. Operation Modes

| Mode | Description | Priority | Notes |
|------|-------------|----------|-------|
| Interactive (TUI) | Full terminal UI with editor, output, status | Must-have | |
| Print mode (`-p`) | Non-interactive: prompt → response → exit | Must-have | Also handles piped stdin |
| JSON mode (`--mode json`) | All events as JSON lines on stdout | Nice-to-have | For tooling |
| RPC mode (`--mode rpc`) | JSONL protocol over stdin/stdout | Should-have | For IDE embedding |
| SDK / Embedded | `createAgentSession()` in-process API | Should-have | Go library usage |

---

## 3. CLI Interface

| Feature | Description | Priority | Notes |
|---------|-------------|----------|-------|
| Flag system | --provider, --model, --thinking, --tools, etc. | Must-have | |
| Extension-registered flags | Plugins add CLI flags | Nice-to-have | |
| File arguments | `pi @prompt.md @screenshot.png` | Must-have | |
| Pipe input | `cat README.md | pi -p "summarize"` | Must-have | |
| Environment variables | API keys, dir overrides, offline mode | Must-have | |
| Version / help flags | -v, -h | Must-have | |
| Session options | -c (continue), -r (resume), --session, --fork, --no-session | Must-have | |
| Resource options | --extension, --skill, --prompt-template, --theme, --no-* | Should-have | |
| Tool options | --tools allowlist, --no-builtin-tools, --no-tools | Should-have | |

---

## 4. Session Management

| Feature | Description | Priority | Notes |
|---------|-------------|----------|-------|
| JSONL format | Tree-structured entries with id/parentId | Must-have | v3 format |
| Auto-save | Per working directory in ~/.caloric/sessions/ | Must-have | |
| /resume | Interactive session picker with search/delete | Must-have | |
| /new | Start fresh session | Must-have | |
| /name | Human-readable session display name | Must-have | |
| /session | Show session info (file, ID, messages, tokens, cost) | Must-have | |
| /tree | Navigate session tree, branch in-place | Must-have | |
| /fork | New session from previous user message | Must-have | |
| /clone | Duplicate current branch to new session | Should-have | |
| /export | Export to HTML | Nice-to-have | |
| /share | Upload as private GitHub gist | Nice-to-have | |
| Session labels/bookmarks | `/tree` entry labels with Shift+L | Should-have | |
| Session info entries | Metadata (name, parent session tracking) | Must-have | |
| Branch summarization | Summarize abandoned branches on /tree switch | Should-have | |
| Fork from other projects | `--fork` with path from any project | Should-have | |

### Session Entry Types

| Entry Type | Purpose | Priority |
|------------|---------|----------|
| SessionHeader | Metadata (version, id, cwd, parentSession) | Must-have |
| SessionMessageEntry | User/Assistant/ToolResult messages | Must-have |
| ModelChangeEntry | Mid-session model switch | Should-have |
| ThinkingLevelChangeEntry | Mid-session thinking change | Should-have |
| CompactionEntry | Context compaction summary | Must-have |
| BranchSummaryEntry | Summarized abandoned branch | Should-have |
| CustomEntry | Extension state (not in LLM context) | Nice-to-have |
| CustomMessageEntry | Extension messages (in LLM context) | Nice-to-have |
| LabelEntry | User bookmark on entry | Should-have |
| SessionInfoEntry | Display name, metadata | Must-have |

---

## 5. Provider System

| Feature | Description | Priority | Notes |
|---------|-------------|----------|-------|
| Multi-provider | 20+ providers (Anthropic, OpenAI, Google, etc.) | Must-have | Start with Anthropic |
| OAuth auth | Login via subscription (/login) | Should-have | |
| API key auth | Environment variable based | Must-have | |
| Custom provider | `registerProvider()` API via extensions | Nice-to-have | Config file driven |
| Auth file | `~/.pi/auth.json` for persisted credentials | Should-have | |
| Provider overrides | baseUrl, headers, api, models in settings | Should-have | |
| Per-model overrides | Customize specific built-in models | Should-have | |
| Model configuration | id, name, reasoning, contextWindow, maxTokens, cost, input types | Must-have | |
| Thinking level map | Per-model mapping of pi levels to provider values | Should-have | |
| Model cycling | Ctrl+P to cycle models | Should-have | |
| Scoped model sets | `--models` / `enabledModels` for cycling subset | Nice-to-have | |
| --list-models | CLI listing of available models | Should-have | |

### Supported Provider APIs

| API Type | Providers |
|----------|-----------|
| anthropic-messages | Anthropic, Amazon Bedrock, Cloudflare AI Gateway, custom proxies |
| openai-completions | OpenAI, Azure OpenAI, DeepSeek, Groq, Cerebras, Fireworks, Together, xAI, OpenRouter, etc. |
| openai-responses | OpenAI Responses API |
| google-generative-ai | Google Gemini, Google Vertex |

---

## 6. Thinking / Reasoning

| Feature | Description | Priority |
|---------|-------------|----------|
| 6 thinking levels | off, minimal, low, medium, high, xhigh | Must-have |
| Editor border colors | Different border per thinking level | Should-have |
| Thinking content blocks | Render in TUI with dedicated style | Should-have |
| Per-model support flag | Model declares reasoning capability | Must-have |
| Per-model thinking budget | Configurable max thinking tokens | Should-have |

---

## 7. Built-in Tools

| Tool | Description | Priority | Notes |
|------|-------------|----------|-------|
| read | Read file contents | Must-have | |
| write | Write file contents | Must-have | |
| edit | Edit file via exact text replacement | Must-have | Multi-edit support |
| bash | Execute shell commands | Must-have | |
| grep | Search file contents | Must-have | |
| find | Find files by pattern | Must-have | |
| ls | List directory contents | Should-have | |

### Tool System Features

| Feature | Description | Priority |
|---------|-------------|----------|
| Tool allowlisting | `--tools` restrict to specific tools | Should-have |
| Tool deny | `--no-builtin-tools`, `--no-tools` | Should-have |
| Tool override | Extensions override built-in tools by name | Nice-to-have |
| Custom tool rendering | renderCall, renderResult per tool | Should-have |
| Self-shell rendering | Tool controls its own shell framing | Nice-to-have |
| JSON Schema params | TypeBox for parameter validation | Must-have |
| StringEnum | Google-compatible enum definition | Should-have |
| Argument preparation | Compatibility shim for resumed session args | Nice-to-have |
| Tool cancellation | AbortSignal for long-running tools | Must-have |
| Progress streaming | onUpdate for streaming progress | Should-have |
| Early termination | terminate: true skips follow-up LLM call | Nice-to-have |
| Keybinding hints | keyHint() in tool output | Nice-to-have |
| Remote operations | Pluggable ops for SSH, containers, etc. | Nice-to-have |
| Bash spawn hooks | Adjust command/cwd/env before execution | Nice-to-have |
| File mutation queue | Per-file serialization for concurrent safety | Must-have |
| Output truncation | 50KB / 2000 line limits | Must-have |

---

## 8. Extension System

| Feature | Description | Priority | Notes |
|---------|-------------|----------|-------|
| Extension API | Full TypeScript API | Nice-to-have | Complex in Go |
| registerTool | Custom tool registration | Should-have | Config-driven |
| registerCommand | Custom slash commands | Should-have | |
| registerShortcut | Custom keyboard shortcuts | Nice-to-have | |
| registerFlag | Custom CLI flags | Nice-to-have | |
| registerProvider | Dynamic provider registration | Nice-to-have | |
| registerMessageRenderer | Custom TUI message rendering | Nice-to-have | |
| Event hooks | 15+ lifecycle events | Should-have | |
| UI methods | select, confirm, input, editor, custom, notify | Should-have | |
| State persistence | appendEntry for extension data | Nice-to-have | |
| Session labels | pi.setLabel() | Nice-to-have | |
| Custom messages | pi.sendMessage() with customType | Nice-to-have | |
| Inter-extension events | pi.events.emit/on | Nice-to-have | |
| Extensions loaded from | dirs, settings, packages, CLI | Should-have | |

### Extension Event Hooks

| Event | Trigger | Priority |
|-------|---------|----------|
| session_start | Session loaded/created | Should-have |
| session_shutdown | Session ending | Nice-to-have |
| session_before_switch | Before switching session | Nice-to-have |
| session_before_fork | Before fork/clone | Nice-to-have |
| session_before_compact | Before compaction | Should-have |
| session_before_tree | Before /tree navigation | Nice-to-have |
| agent_start | Agent begins processing | Should-have |
| agent_end | Agent completes | Should-have |
| before_agent_start | Before system prompt built | Should-have |
| turn_start | New turn begins | Should-have |
| turn_end | Turn completes | Should-have |
| tool_call | Before tool execution | Should-have |
| input | User input before processing | Should-have |
| model_select | Model switch | Nice-to-have |
| user_bash | User-bash command (! prefix) | Should-have |
| before_provider_request | Before LLM API call | Nice-to-have |
| after_provider_response | After LLM API response | Nice-to-have |

---

## 9. Skill System

| Feature | Description | Priority |
|---------|-------------|----------|
| Agent Skills standard | Markdown skill definitions with frontmatter | Must-have |
| On-demand loading | Descriptions always in context, full on read | Must-have |
| /skill:name commands | Invoke skills via slash | Should-have |
| Progressive disclosure | Only descriptions in system prompt | Must-have |
| Skill frontmatter | name, description, license, compatibility, metadata | Must-have |
| Skill validation | Basic spec compliance checking | Should-have |
| Cross-harness compat | Use skills from Claude Code / OpenAI Codex | Should-have |
| Skill locations | Global + project + packages | Should-have |

---

## 10. Prompt Templates

| Feature | Description | Priority |
|---------|-------------|----------|
| Markdown snippets | /command expands template | Should-have |
| Positional args | $1, $2, $@, ${@:N:L} | Should-have |
| Frontmatter | description, argument-hint | Should-have |
| Autocomplete | Show in dropdown with hint | Should-have |
| Template locations | Global + project + packages | Should-have |

---

## 11. Theme System

| Feature | Description | Priority |
|---------|-------------|----------|
| 51 color tokens | Full UI color system | Should-have |
| JSON format | Vars, named references | Should-have |
| Hot reload | Edit theme file → instant apply | Nice-to-have |
| Dark/light built-in | Default themes | Should-have |
| Variable references | vars object for reusable colors | Should-have |
| HTML export colors | Separate export color config | Nice-to-have |
| 256-color support | xterm palette fallback | Should-have |
| Truecolor | 24-bit RGB (modern terminals) | Must-have |

---

## 12. Package System

| Feature | Description | Priority | Notes |
|---------|-------------|----------|-------|
| Bundle resources | extensions + skills + prompts + themes | Nice-to-have | Go plugin equiv TBD |
| Install sources | npm, git, local paths | Nice-to-have | |
| Version pinning | Tagged git, pinned npm | Nice-to-have | |
| Project-local install | `.pi/` directory | Nice-to-have | |
| Enable/disable per resource | pi config command | Nice-to-have | |
| Auto-discovery | Conventional directories | Nice-to-have | |
| Npm install hook | Git package dependency install | Nice-to-have | |

---

## 13. Compaction

| Feature | Description | Priority | Notes |
|---------|-------------|----------|-------|
| Auto-compaction | Triggered when context is full | Must-have | |
| Manual compact | /compact [instructions] | Must-have | |
| Reserve tokens | Configurable buffer for response | Must-have | |
| Keep recent tokens | Configurable budget for recent context | Must-have | |
| Split turn handling | Mid-turn cut when single turn exceeds budget | Should-have | |
| Structured summary | Goal/Progress/Decisions/Next Steps format | Should-have | |
| File tracking | Cumulative read/modified files across compactions | Should-have | |
| Extension hooks | Custom summarization via event | Nice-to-have | |
| Overflow recovery | Auto-retry after compaction on overflow | Should-have | |
| Entry in session | CompactionEntry with summary + metadata | Must-have | |

---

## 14. Message Queue

| Feature | Description | Priority |
|---------|-------------|----------|
| Steering messages | Queue during tool execution, deliver after turn | Should-have |
| Follow-up messages | Queue, deliver after agent finishes | Should-have |
| Delivery modes | one-at-a-time vs all | Should-have |
| Queue state | Track pending message counts | Should-have |

---

## 15. Input / Editor

| Feature | Description | Priority |
|---------|-------------|----------|
| File reference | @ fuzzy-search project files | Must-have |
| Path completion | Tab to complete paths | Must-have |
| Multi-line input | Shift+Enter | Must-have |
| Image paste | Ctrl+V paste images | Should-have |
| Shell command prefix | ! and !! for bash commands | Must-have |
| External editor | Ctrl+G opens $EDITOR | Should-have |
| Autocomplete providers | Layered custom completion | Nice-to-have |
| Custom editor replacement | Extensions replace editor component | Nice-to-have |
| Paste-to-editor with collapse | Smart paste handling | Should-have |

---

## 16. Output Display

| Feature | Description | Priority |
|---------|-------------|----------|
| Markdown rendering | Syntax-highlighted markdown | Must-have |
| Image rendering | Kitty/iTerm2/Ghostty/WezTerm protocol | Should-have |
| Tool output boxes | Collapsible, colored by status | Should-have |
| Thinking display | Dedicated thinking renderer | Should-have |
| Diff highlighting | Green/red/gray for diff lines | Should-have |
| Custom message rendering | Extension-defined renderers | Nice-to-have |
| Widgets | Persistent content above/below editor | Nice-to-have |
| Status indicators | Footer status per extension | Nice-to-have |
| Custom footer | Replace default footer | Nice-to-have |
| Footer data | Git branch, model, tokens, cost | Must-have |
| Overlay components | Floating modal UI | Nice-to-have |
| Keybinding hints | Display configured keys in UI | Nice-to-have |

---

## 17. Auto-Retry

| Feature | Description | Priority |
|---------|-------------|----------|
| Transient error retry | Overloaded, rate limit, 5xx | Must-have |
| Configurable attempts | Max retry count | Should-have |
| Abortable | Cancel in-progress retry | Should-have |
| Events | retry_start / retry_end events | Should-have |

---

## 18. Configuration System

| Feature | Description | Priority |
|---------|-------------|----------|
| Global config | ~/.caloric/config.yaml | Must-have |
| Project config | .caloric/config.yaml | Must-have |
| CLI overrides | Flags > config > defaults | Must-have |
| Context files | AGENTS.md / SYSTEM.md walking | Must-have |
| System prompt override | .pi/SYSTEM.md (replace) | Should-have |
| System prompt append | APPEND_SYSTEM.md | Should-have |
| Model cycling config | enabledModels list | Should-have |
| Setting groups | Model, thinking, UI, compaction, retry, etc. | Must-have |

---

## 19. Keybindings

| Category | Actions | Priority |
|----------|---------|----------|
| Cursor movement | up/down/left/right, word jumps, line start/end | Must-have |
| Deletion | char/word/line delete, kill line | Must-have |
| Input | submit, newline, tab | Must-have |
| Kill ring | yank, kill, cycle kills | Should-have |
| Clipboard/selection | copy, cut, paste, select all | Should-have |
| Application | abort, quit, clear editor, reload | Must-have |
| Sessions | resume, new, rename, tree, fork, clone | Must-have |
| Models/thinking | cycle model, cycle thinking, model selector | Should-have |
| Display | collapse/expand tools, collapse thinking | Should-have |
| Tree navigation | navigate, fold/unfold, label, filter | Should-have |
| Scoped models | forward/backward cycle | Nice-to-have |
| Custom keybindings | Configure via keybindings.json | Should-have |

---

## 20. File Tracking

| Feature | Description | Priority |
|---------|-------------|----------|
| Per-compaction files | readFiles, modifiedFiles lists | Should-have |
| Cumulative across compactions | Preserved file history | Should-have |
| Branch summary files | Same structure for branch switches | Nice-to-have |
| Extension access | details field for custom implementations | Nice-to-have |

---

## Near-Term Exclusion Candidates

These are features that could be deferred or handled differently:

| Feature | Rationale |
|---------|-----------|
| Extension system (TypeScript dynamic) | Hard in Go; replace with config-driven + WASM/subprocess |
| Package system | Wait until extension system design is settled |
| Skill loading from other harnesses | Low priority |
| Session sharing (GitHub gist) | Low priority |
| Overlay components | Low priority (TUI polish phase) |
| Session export to HTML | Low priority |
| Interactive session picker fancy UX | MVP can use simpler approach |
| Image paste/rendering | Low priority initially |
| Custom editors (vim mode) | Low priority |
| Inter-extension events | Low priority until extension system is mature |

---

## Key Integrations

| Integration | Pi Approach | Caloric Priority |
|-------------|-------------|-----------------|
| Provider auth | OAuth subscription + API keys | API keys first |
| Shell | Spawn subprocess, bash tool | Same approach |
| File system | Direct file I/O tools | Same approach |
| Git | Through bash tool + extension hooks | Same approach |
| tmux | Through bash tool | Same approach |
| SSH | Extension-based remote ops | Config-driven |
| Container sandbox | Extension-based | Config-driven |

---

## References

- [[pi-coding-agent]]
- [[three-layer-architecture]]
- [[caloric]]
- [[SRC-2026-05-29-002]] — Pi README
- [[SRC-2026-05-29-003]] — Pi package.json
- [[SRC-2026-05-29-004]] — Pi docs overview
