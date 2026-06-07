---
type: analysis
status: draft
created: 2026-06-06
---

# Pi Feature Spec — Coverage Gap Analysis

**Audience:** XOR implementation planning. Maps every feature in [[pi-feature-spec]] to existing Beads issues, existing code, or identifies gaps requiring new issues.

## Coverage Key

| Status | Meaning |
|--------|---------|
| ✅ **Covered** | Implemented in code and/or tracked by a Beads issue |
| ⚠️ **Partial** | Some parts implemented/tracked, some missing |
| ❌ **GAP** | No issue and no implementation |
| ⏭️ **Deferred** | Explicitly listed in Near-Term Exclusion Candidates |

---

## §1: Agent Loop ✅

| Feature | Status | Notes |
|---------|--------|-------|
| Agent loop | ✅ | `xor-agent/agent.go` — `Prompt()`, `buildSystemPrompt()` |
| System prompt | ✅ | `agent.go` — `defaultSystemPrompt()`, `buildSystemPrompt()` |
| Context files | ✅ | `xor-agent/context/context_file.go` — AGENTS.md, CLAUDE.md walker |
| Tool injection | ✅ | `xor-agent/tools/registry.go` |
| Turn tracking | ✅ | Session types track user/assistant/tool message roles |

## §2: Operation Modes

| Feature | Status | Notes |
|---------|--------|-------|
| Interactive (TUI) | ✅ | `xor-cli/tui/` — full Bubble Tea TUI |
| Print mode (-p) | ✅ | `xor-cli/main.go` flags dispatch |
| JSON mode | ✅ | **caloric-6y0** — CLI Modes: JSON + RPC |
| RPC mode | ✅ | **caloric-6y0** |
| SDK / Embedded | ✅ | **caloric-jsy** — Phase 14: TS Agent SDK |

## §3: CLI Interface

| Feature | Status | Notes |
|---------|--------|-------|
| Flag system | ✅ | `xor-cli/flags.go`, `xor-cli/config.go` |
| Extension-registered flags | ❌ **GAP** | No mechanism for extensions to add CLI flags |
| File arguments | ✅ | **caloric-57m** |
| Pipe input | ✅ | **caloric-57m** |
| Environment variables | ✅ | `xor-cli/env.go` |
| Version / help flags | ✅ | `xor-cli/flags.go` has -v, -h |
| Session options | ✅ | **caloric-57m** covers -c, -r, --fork, --clone, --no-session |
| Resource options (--extension, --skill, --prompt-template, --theme, --no-\*) | ❌ **GAP** | No flags to enable/disable extensions, skills, templates, or themes at CLI |
| Tool options (--tools allowlist, --no-builtin-tools, --no-tools) | ⚠️ Partial | **caloric-phj** covers allowlist/denylist concepts; not wired to CLI flags |

## §4: Session Management

| Feature | Status | Notes |
|---------|--------|-------|
| JSONL format | ✅ | `xor-agent/session/store_jsonl.go` |
| Auto-save | ✅ | `xor-agent/session/store.go` |
| /resume | ✅ | **caloric-1ov** — session commands |
| /new | ✅ | **caloric-1ov** |
| /name | ✅ | **caloric-1ov** |
| /session (show info) | ❌ **GAP** | Must-have! No slash command to display session file, id, message count, token count, cost |
| /tree | ✅ | **caloric-1ov** |
| /fork | ✅ | **caloric-1ov** |
| /clone | ✅ | **caloric-1ov** |
| /export | ✅ | **caloric-1ov** |
| /share | ⏭️ Deferred | Near-term exclusion (GitHub gist) |
| Session labels/bookmarks | ❌ **GAP** | Should-have — /tree entry labels with Shift+L |
| Session info entries | ✅ | `xor-agent/session/types.go` — SessionInfo, SessionHeader entries |
| Branch summarization | ⚠️ Partial | `xor-agent/session/tree.go` has `collectAbandoned()` but no summary generation wired |
| Fork from other projects | ❌ **GAP** | Should-have — `--fork` with path from any project |

## §5: Provider System

| Feature | Status | Notes |
|---------|--------|-------|
| Multi-provider | ✅ | `xor-llm/provider.go` interface; `xor-llm/opencodego/` provider implemented |
| OAuth auth | ❌ **GAP** | Should-have — /login subscription flow |
| API key auth | ✅ | `xor-cli/env.go` environment variable handling |
| Custom provider (config-driven) | ⏭️ Deferred | Nice-to-have; wait until extension system matures |
| Auth file (~/.xor/auth.json) | ✅ | **caloric-yxy** |
| Provider overrides (baseUrl, headers, api, models) | ✅ | `xor-cli/config.go` has `BaseURL` field; flags override provider settings |
| Per-model overrides | ❌ **GAP** | Should-have — customize specific built-in models (context window, maxTokens, cost) |
| Model configuration | ✅ | `xor-llm/model.go`, `xor-llm/model_registry.go` |
| Thinking level map | ✅ | `xor-llm/thinking.go` |
| Model cycling (Ctrl+P) | ✅ | **caloric-yxy** |
| Scoped model sets | ❌ **GAP** | Nice-to-have — `--models` / `enabledModels` for cycling subset |
| --list-models | ✅ | **caloric-yxy** |

## §6: Thinking / Reasoning

| Feature | Status | Notes |
|---------|--------|-------|
| 6 thinking levels | ✅ | **caloric-7w0** — off, minimal, low, medium, high, xhigh |
| Editor border colors | ✅ | **caloric-7w0** |
| Thinking content blocks | ✅ | **caloric-7w0** |
| Per-model support flag | ✅ | `xor-llm/model.go` — reasoning field |
| Per-model thinking budget | ✅ | **caloric-7w0** |

## §7: Built-in Tools

| Feature | Status | Notes |
|---------|--------|-------|
| read | ✅ | `xor-agent/tools/read.go` |
| write | ✅ | `xor-agent/tools/write.go` |
| edit | ✅ | `xor-agent/tools/edit.go` |
| bash | ✅ | `xor-agent/tools/bash.go` |
| grep | ✅ | `xor-agent/tools/grep.go` |
| find | ✅ | `xor-agent/tools/find.go` |
| ls | ✅ | `xor-agent/tools/ls.go` |
| Tool allowlisting | ✅ | **caloric-phj** |
| Tool deny | ✅ | **caloric-phj** |
| Tool override | ✅ | **caloric-phj** |
| Custom tool rendering | ✅ | **caloric-phj** |
| Self-shell rendering | ❌ **GAP** | Nice-to-have — tool controls its own shell framing |
| JSON Schema params | ✅ | `xor-agent/tools/types.go` — ToolDefinition with Parameters |
| StringEnum | ❌ **GAP** | Should-have — Google-compatible enum definition for tool parameters |
| Argument preparation | ❌ **GAP** | Nice-to-have — compatibility shim for resumed session args |
| Tool cancellation (AbortSignal) | ✅ | Context cancellation in read.go, grep.go, bash.go; abortChan in bridge.go |
| Progress streaming | ✅ | **caloric-phj** |
| Early termination (terminate:true) | ✅ | **caloric-phj** |
| Keybinding hints | ❌ **GAP** | Nice-to-have — keyHint() in tool output |
| Remote operations | ✅ | **caloric-phj** |
| Bash spawn hooks | ✅ | **caloric-phj** |
| File mutation queue | ✅ | **caloric-phj** |
| Output truncation | ✅ | `xor-agent/tools/truncation.go` — 50KB/2000 line limits |

## §8: Extension System

| Feature | Status | Notes |
|---------|--------|-------|
| Extension API | ✅ | `xor-extension/sdk/` — SDK module; **caloric-ewq** for Capn Proto RPC |
| registerTool | ✅ | **caloric-5iw** |
| registerCommand | ✅ | **caloric-5iw** |
| registerShortcut | ❌ **GAP** | Nice-to-have — custom keyboard shortcuts from extensions |
| registerFlag | ❌ **GAP** | Nice-to-have — custom CLI flags from extensions |
| registerProvider | ❌ **GAP** | Nice-to-have — dynamic provider registration |
| registerMessageRenderer | ❌ **GAP** | Nice-to-have — custom TUI message rendering |
| Event hooks (15+ lifecycle events) | ✅ | **caloric-5iw** covers 10 hooks; more can be added incrementally |
| UI methods (select, confirm, input, editor, custom, notify) | ❌ **GAP** | Should-have — extension UI interaction methods |
| State persistence | ❌ **GAP** | Nice-to-have — appendEntry for extension data |
| Session labels (pi.setLabel()) | ❌ **GAP** | Nice-to-have — from extensions |
| Custom messages (pi.sendMessage()) | ❌ **GAP** | Nice-to-have — customType messages |
| Inter-extension events | ✅ | **caloric-ewq** — Capn Proto RPC for inter-extension events |
| Extensions loaded from (dirs, settings, packages) | ✅ | `xor-agent/extension/discovery.go` — 3-tier discovery |

## §9: Skill System

| Feature | Status | Notes |
|---------|--------|-------|
| Agent Skills standard | ✅ | `xor-agent/skills/skill.go`, `skills/loader.go` |
| On-demand loading | ✅ | Descriptions always in context |
| /skill:name commands | ⚠️ Partial | Skills loader exists; /skill CLI command not yet wired in TUI |
| Progressive disclosure | ✅ | `skill.go` — PromptOnly field |
| Skill frontmatter | ✅ | `skill.go` — Name, Description |
| Skill validation | ❌ **GAP** | Should-have — basic spec compliance checking |
| Cross-harness compat | ⏭️ Deferred | Near-term exclusion; listed explicitly |
| Skill locations (global + project + packages) | ✅ | `xor-agent/skills/loader.go` |

## §10: Prompt Templates

| Feature | Status | Notes |
|---------|--------|-------|
| Markdown snippets | ✅ | `xor-agent/prompts/template.go`, `loader.go` |
| Positional args | ✅ | Template system supports $1, $2 |
| Frontmatter | ✅ | Description, argument-hint |
| Autocomplete | ⚠️ Partial | Template loading exists; autocomplete in TUI not wired |
| Template locations | ✅ | Global + project + packages |

## §11: Theme System

| Feature | Status | Notes |
|---------|--------|-------|
| 51 color tokens | ✅ | **caloric-eiz** |
| JSON format | ✅ | **caloric-eiz** |
| Hot reload | ✅ | **caloric-eiz** |
| Dark/light built-in | ✅ | **caloric-eiz** |
| Variable references | ✅ | **caloric-eiz** |
| HTML export colors | ❌ **GAP** | Nice-to-have — separate export color config |
| 256-color support | ✅ | **caloric-eiz** |
| Truecolor | ✅ | **caloric-eiz** |

## §12: Package System ✅

All features Nice-to-have, deferred by spec. No action needed.

## §13: Compaction

| Feature | Status | Notes |
|---------|--------|-------|
| Auto-compaction | ✅ | `xor-agent/compaction.go`, tests |
| Manual /compact | ✅ | **caloric-cbr** covers /compact command |
| Reserve tokens | ✅ | CompactionConfig.ReserveTokens |
| Keep recent tokens | ✅ | CompactionConfig.KeepRecent |
| Split turn handling | ✅ | `compaction.go` implements turn-boundary splitting |
| Structured summary | ✅ | `compaction_summary.go` |
| File tracking | ✅ | `file_tracker.go` |
| Extension hooks | ❌ **GAP** | Nice-to-have — event hook for compaction |
| Overflow recovery | ❌ **GAP** | Should-have — auto-retry after compaction on overflow |
| Entry in session | ✅ | CompactionEntry in `session/types.go` |

## §14: Message Queue

| Feature | Status | Notes |
|---------|--------|-------|
| Steering messages | ✅ | `xor-cli/message_queue.go` exists; **caloric-hqu** |
| Follow-up messages | ✅ | **caloric-hqu** |
| Delivery modes | ✅ | **caloric-hqu** |
| Queue state | ✅ | Implementation tracks pending counts |

## §15: Input / Editor

| Feature | Status | Notes |
|---------|--------|-------|
| File reference @ | ✅ | **caloric-0tt** |
| Path completion | ✅ | **caloric-0tt** |
| Multi-line input | ✅ | TUI editor supports Shift+Enter |
| Image paste | ✅ | **caloric-0tt** |
| Shell command prefix !/!! | ✅ | **caloric-0tt** |
| External editor Ctrl+G | ✅ | **caloric-0tt** |
| Autocomplete providers | ❌ **GAP** | Should-have — layered custom completion; **caloric-0tt** covers basic @ fuzzy |
| Custom editor replacement | ⏭️ Deferred | Near-term exclusion |
| Paste-to-editor with collapse | ⏭️ Deferred | Near-term exclusion (smart paste) |

## §16: Output Display

| Feature | Status | Notes |
|---------|--------|-------|
| Markdown rendering | ✅ | TUI viewport with glamour markdown rendering |
| Image rendering | ⏭️ Deferred | Near-term exclusion |
| Tool output boxes | ✅ | `xor-cli/tui/toolbox.go` — collapsible, colored by status |
| Thinking display | ✅ | **caloric-7w0**, **caloric-pns** |
| Diff highlighting | ✅ | **caloric-pns** |
| Custom message rendering | ❌ **GAP** | Nice-to-have — extension-defined renderers |
| Widgets | ⏭️ Deferred | Near-term exclusion |
| Status indicators | 😎 **Implied** TUI footer exists | Nice-to-have — per-extension status |
| Custom footer | ❌ **GAP** | Nice-to-have — replace default footer |
| Footer data | ✅ | TUI footer shows model, tokens, cost |
| Overlay components | ⏭️ Deferred | Near-term exclusion |
| Keybinding hints | ❌ **GAP** | Nice-to-have — display configured keys in UI |

## §17: Auto-Retry

| Feature | Status | Notes |
|---------|--------|-------|
| Transient error retry | ✅ | `xor-cli/retry.go`, `retry_test.go` |
| Configurable attempts | ✅ | RetryConfig.MaxAttempts |
| Abortable | ❌ **GAP** | Should-have — cancel in-progress retry |
| Events (retry_start / retry_end) | ❌ **GAP** | Should-have — integrate with extension event system |

## §18: Configuration System

| Feature | Status | Notes |
|---------|--------|-------|
| Global config | ✅ | `xor-cli/config_loader.go` — ~/.xor/config.yaml |
| Project config | ✅ | `.xor/config.yaml` discovery |
| CLI overrides | ✅ | 4-layer precedence (defaults < global < project < CLI) |
| Context files | ✅ | `xor-agent/context/context_file.go` — AGENTS.md walker |
| System prompt override (SYSTEM.md) | ✅ | `context_file.go` — ContextKindReplace |
| System prompt append (APPEND_SYSTEM.md) | ✅ | `context_file.go` — ContextKindAppend |
| Model cycling config (enabledModels) | ❌ **GAP** | Should-have — list of models for Ctrl+P cycling |
| Setting groups | ✅ | Config struct groups by concern |

## §19: Keybindings

| Feature | Status | Notes |
|---------|--------|-------|
| Cursor, deletion, input | ✅ | **caloric-6ap** |
| Kill ring | ✅ | **caloric-6ap** |
| Clipboard/selection | ✅ | **caloric-6ap** |
| Application (abort, quit) | ✅ | **caloric-6ap** |
| Sessions | ✅ | **caloric-6ap** |
| Models/thinking | ✅ | **caloric-6ap** |
| Display collapse | ✅ | **caloric-6ap** |
| Tree navigation | ✅ | **caloric-6ap** |
| Scoped models | ✅ | **caloric-6ap** |
| Custom keybindings (keybindings.json) | ✅ | **caloric-6ap** |

## §20: File Tracking

| Feature | Status | Notes |
|---------|--------|-------|
| Per-compaction files | ✅ | `xor-agent/file_tracker.go` |
| Cumulative across compactions | ✅ | file_tracker.go accumulates |
| Branch summary files | ⚠️ Partial | tree.go has tracking; summary files not wired |
| Extension access | ❌ **GAP** | Nice-to-have — details field for custom implementations |

---

## Summary of Actionable Gaps

### Must-have Gaps (HIGH priority — missing issue)

| # | Section | Feature | Description | Priority |
|---|---------|---------|-------------|----------|
| 1 | §4 | `/session` command | Show session info: file path, ID, message count, token count, cost | **Must-have** |

### Should-have Gaps

| # | Section | Feature | Description |
|---|---------|---------|-------------|
| 2 | §3 | Resource CLI flags | `--extension`, `--skill`, `--prompt-template`, `--theme`, `--no-*` flags |
| 3 | §3 | Tool CLI flags | `--tools allowlist`, `--no-builtin-tools`, `--no-tools` wired to CLI |
| 4 | §4 | Session labels/bookmarks | Shift+L on /tree entries for navigation |
| 5 | §4 | Branch summarization | Generate summaries for abandoned branches on /tree switch |
| 6 | §4 | Fork from other projects | `--fork` with path from any project directory |
| 7 | §5 | OAuth auth | /login subscription flow |
| 8 | §5 | Per-model overrides | Customize specific built-in models (context window, maxTokens, cost) |
| 9 | §7 | StringEnum tool param | Google-compatible enum definition in JSON Schema params |
| 10 | §8 | Extension UI methods | select, confirm, input, editor, custom, notify for extensions |
| 11 | §9 | Skill validation | Basic spec compliance checking for skill files |
| 12 | §13 | Overflow recovery | Auto-retry after compaction when context overflow persists |
| 13 | §17 | Abortable retry | Cancel in-progress retry cycle |
| 14 | §17 | Retry events | retry_start / retry_end events in extension system |
| 15 | §18 | Model cycling config | enabledModels list for Ctrl+P cycling subset |

### Nice-to-have Gaps (low priority, track if convenient)

| # | Section | Feature |
|---|---------|---------|
| 16 | §3 | Extension-registered CLI flags |
| 17 | §7 | Self-shell rendering (tool controls shell framing) |
| 18 | §7 | Argument preparation (compatibility shim for resumed sessions) |
| 19 | §7 | Keybinding hints in tool output |
| 20 | §8 | registerShortcut from extensions |
| 21 | §8 | registerFlag from extensions |
| 22 | §8 | registerProvider from extensions |
| 23 | §8 | registerMessageRenderer from extensions |
| 24 | §8 | State persistence (appendEntry) for extensions |
| 25 | §8 | Session labels from extensions (pi.setLabel()) |
| 26 | §8 | Custom messages from extensions (pi.sendMessage()) |
| 27 | §11 | HTML export colors in theme |
| 28 | §13 | Extension hooks for compaction |
| 29 | §16 | Custom message rendering from extensions |
| 30 | §16 | Status indicators per extension |
| 31 | §16 | Custom footer replacement |
| 32 | §16 | Keybinding hints in TUI |
| 33 | §20 | Extension access to file tracking details |

---

## Key Findings

1. **Excellent core coverage**: Agent loop, all 7 built-in tools, session storage, compaction, print mode, and basic TUI are implemented. 19 of 20 spec sections have at least partial coverage.

2. **Only 1 Must-have gap**: The `/session` command (show session info) is the sole Must-have feature without coverage. This is a small feature — display file path, ID, message count, token usage, and cost.

3. **14 Should-have gaps** identified, most of which are additive (new CLI flags, extension APIs, retry improvements) rather than foundational.

4. **Already implemented (no issue needed)**: Several features I initially flagged as gaps turned out to already be in the codebase:
   - System prompt override via SYSTEM.md ✅
   - System prompt append via APPEND_SYSTEM.md ✅
   - Provider overrides (BaseURL, flags) ✅
   - Tool cancellation via context (AbortSignal) ✅
   - Split turn handling in compaction ✅
   - Branch summarization data model ✅

5. **Spec-aligned deferrals**: 10+ features are explicitly called out as Near-Term Exclusion Candidates in the Pi Feature Spec and are correctly deprioritized.

## References

- [[pi-feature-spec]] — Full Pi feature inventory
- [[xor-snowball-phases]] — Phase breakdown and dependency graph
- [[xor-implementation-roadmap]] — Snowball methodology overview
