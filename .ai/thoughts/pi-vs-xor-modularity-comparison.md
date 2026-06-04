# Pi vs Xor: Comprehensive Modularity Comparison

> Generated: 2026-06-03
> Purpose: Compare the [[pi-coding-agent]] (TypeScript, v0.76.0) feature architecture against [[xor]]'s Go-based three-layer design for modularity, extensibility, and architectural decisions.

---

## 1. Executive Summary

Pi is a **TypeScript/Node.js monolith** that achieves modularity through a **dynamic runtime extension API** — extensions register tools, hooks, commands, and UI components at runtime via a rich TypeScript SDK. Its strength is ecosystem integration (npm, `registerTool()`, 17 event hooks) and immediate, dynamic customization.

Xor is a **Go native binary** that achieves modularity through a **compile-time + subprocess plugin architecture**. It separates concerns into three explicit layers (`xor-llm` → `xor-agent` → `xor-cli`), uses config-driven tool overrides, JSONL subprocess extensions (MCP-like), and a profile-inheritance + `ship` model for producing self-contained agent appliances. Its strength is zero-dependency deployment, explicit layering, and operational simplicity.

**The defining difference:** Pi achieves modularity *at runtime* via API calls; Xor achieves modularity *at design time* via separation of concerns and *at build time* via binary embedding. Pi gives extension authors a rich dynamic harness; Xor gives operators a stable, portable, statically-linked appliance.

---

## 2. Subsystem Comparison Table

### Layer: xor-llm (LLM Library)

| Subsystem | Layer | Pi Approach | Xor Approach | Key Differences | Xor Status |
|-----------|-------|-------------|--------------|-----------------|------------|
| **Provider System** | llm | 20+ providers via 4 API families (anthropic-messages, openai-completions, openai-responses, google-generative-ai); OAuth subscription + API key auth; `registerProvider()` extension API | Go `Provider` interface with `Complete()`, `CompleteStream()`, `Models()`; config-driven custom providers via `baseUrl` + `api` + `models`; Registry pattern | Xor uses explicit Go interface + Registry; Pi uses JS duck-typing. Xor's config-driven custom providers replace Pi's dynamic `registerProvider()` API | **Spec** |
| **Model System** | llm | Model config in settings (id, name, reasoning, contextWindow, maxTokens, cost, input types); model cycling (Ctrl+P); scoped model sets | Go `Model` struct with same fields; `ModelRegistry` with `Find(pattern)` supporting `"provider/id"` shorthand; built-in list matching Pi's | Structurally equivalent; Xor uses registry pattern instead of settings bag; adds shorthand resolution | **Spec** |
| **Message Types & Streaming** | llm | ContentBlock types (text, tool_use, tool_result, thinking, image); streaming via tool output events | Go tagged union `ContentBlock` struct with same types; `StreamEvent` channel with discriminated type; `Request`/`Response` structs | Structurally equivalent; Xor uses Go typed channels vs JS event streams | **Spec** |
| **Thinking / Reasoning** | llm | 6 levels (off→xhigh); per-model thinking budget; editor border colors; dedicated TUI renderer | Same 6 levels; per-provider budget mapping via YAML (`thinking.budgets`); per-model `Reasoning` flag | Equivalent levels and budgets; Xor adds explicit `ThinkingLevelMap` per model; Pi adds TUI-specific rendering | **Spec** |

### Layer: xor-agent (Agent Framework)

| Subsystem | Layer | Pi Approach | Xor Approach | Key Differences | Xor Status |
|-----------|-------|-------------|--------------|-----------------|------------|
| **Agent Loop** | agent | Implicit runtime: receive → LLM → tool → repeat. System prompt built from 6 sources in order. Turn tracking implicit | **Explicit state machine** with 6 states: `idle → thinking → executing → waiting → compacting → error`. `SystemPrompt` struct with 6 components built in exact order (default → context files → skills → tools → SYSTEM.md override → APPEND_SYSTEM.md) | Xor formalizes agent states as a typed enum. Pi's system prompt build is implicit; Xor defines it as a struct with explicit build order. Both have 6 sources in same order | **Spec** |
| **Tool System** | agent | 7 built-in tools (read/write/edit/bash/grep/find/ls); tool allowlisting/deny; `registerTool()` for dynamic registration; JSON Schema via TypeBox; per-file mutation queue; output truncation | Same 7 built-in tools; **two-tier type system** (`ToolDefinition` rich / `AgentTool` lean); config-driven tool override; operations plugin pattern (interfaces for ReadOps, WriteOps, BashOps, etc.); same mutation queue + truncation | Xor's two-tier type system separates extension-facing from runtime-facing. Operations interfaces make every tool's I/O pluggable (SSH, container, sandbox). Pi's `registerTool()` is runtime-dynamic; Xor's is config-driven | **Spec** |
| **Session Management** | agent | JSONL v3 format with id/parentId tree; auto-save in `~/.pi/sessions/`; typical commands (`/resume`, `/new`, `/tree`, `/fork`) | Same JSONL tree format; same commands; adds **labels/bookmarks** and **branch summarization**; Go SDK `session.Prompt()` | Functionally equivalent; Xor adds labels + branch-summary as first-class features. Pi has `/share` (GitHub gist) which Xor defers | **Spec** |
| **Compaction & Summarization** | agent | Auto when `Context > window - reserve`; manual `/compact [instructions]`; structured summary (Goal/Progress/Decisions/Next Steps); file tracking | Same trigger formula (`reserveTokens: 16384`); same structured summary format with 6 sections (adds Files Read / Files Modified); file ops **accumulate** across compactions; CompactionEntry in session | Functionally near-identical; Xor adds cumulative FileOps tracking and explicit section for file changes | **Spec** |
| **Skill System** | agent | Agent Skills standard (SKILL.md + YAML frontmatter); progressive disclosure (descriptions in system prompt, full on read); `/skill:name`; cross-harness compat | Same SKILL.md format with required name + description; same progressive disclosure; same scan-order resolution (global → project → config); same `/skill:name` | **Almost identical** in design — the Agent Skills standard is harness-agnostic. Xor uses `~/.xor/skills/` + `~/.agents/skills/` vs Pi's `~/.pi/skills/` | **Spec** |
| **Prompt Templates** | agent | Markdown snippets with `$1`, `$2`, `$@` args; template sources (global + project + packages) | Same Markdown format; same positional arg syntax; same 3 source scopes; `PromptLoader` with `Expand(name, args)` | **Nearly identical.** Xor's YAML `argument-hint` field maps to Pi's autocomplete hint. Both use filename-as-command-name convention | **Spec** |
| **Context Files** | agent | Walk up dir tree collecting AGENTS.md/CLAUDE.md; `SYSTEM.md` (replace) + `APPEND_SYSTEM.md` (append); `--no-context-files` | Same walk-up discovery; same replace/append semantics; same `--no-context-files` flag; checks `~/.xor/AGENTS.md` | **Near-identical.** Xor adds the global user-level `~/.xor/AGENTS.md` check. Pi stores project overrides in `.pi/` vs Xor's `.xor/` | **Spec** |
| **File Tracking** | agent | Per-compaction readFiles/modifiedFiles lists; cumulative across compactions; extension access via details field | Two `[]string` arrays (`ReadFiles`, `ModifiedFiles`); `accumulateFileOps()` merges across compactions; consumed by compaction + session subsystems | Functionally equivalent; Xor's `FileOps` struct is a named type, which makes it more testable and referencable in config | **Spec** |
| **Extension System** | agent | Dynamic TypeScript API: `registerTool()`, `registerCommand()`, 17 event hooks, UI methods, inter-extension events. Loaded from dirs/settings/packages/CLI | **JSONL subprocess protocol** (MCP-like): agent ↔ extension via stdin/stdout JSONL. 5 lifecycle phases (Load → Handshake → Execute → Shutdown → Reload). 4 extension types (tool, hook, command, render). Hot reload via fsnotify. Go SDK (`api.Serve()`). Context API available (Exec, ReadFile, Fetch, etc.) | **FUNDAMENTALLY DIFFERENT.** Pi's dynamic TS API is flagged as "hard in Go." Xor uses subprocess (WASM/pipes as alternative). Pi: 17 event hooks, inter-extension events. Xor: 5-phase lifecycle, fsnotify hot reload, per-extension binary recompile. Pi extensions are scripts; Xor extensions are compiled binaries | **Spec** |
| **Sandbox Integration** | agent | Extension-based (remote ops / container sandbox via extensions) | **Plugin-based architecture**: `SandboxProvider` interface as a registered extension type. `SandboxRouter` resolves active provider from profile. 3 implementations: `local` (process, default), `docker` (OCI, speculative), `gvisor` (kernel, speculative). Per-tool sandbox routing via `tools.sandboxed` config | **Xor NEW subsystem** — Pi has no equivalent built-in sandbox subsystem. Pi delegates entirely to extensions. Xor makes sandbox a first-class concern with provider abstraction, capability declaration, and per-tool routing | **Draft** |
| **Default Plugins** | agent | Monolithic built-in tools (read/write/edit/bash/grep/find/ls) compiled into agent | Same 7 tools as built-ins; tools are constructors with factory pattern (`NewReadTool(cwd, opts)`) → `CreateAllTools(cwd, opts)` returns `map[ToolName]AgentTool` | Both have the same 7 built-in tools. Xor wraps them in factory constructors and bulk constructors for composability | **Spec** |

### Layer: xor-cli (CLI Layer)

| Subsystem | Layer | Pi Approach | Xor Approach | Key Differences | Xor Status |
|-----------|-------|-------------|--------------|-----------------|------------|
| **Operation Modes** | cli | Interactive (primary); print (`-p`); JSON mode (Nice-to-have); RPC (Should-have); SDK/embedded via npm package | 5 explicit modes: Interactive (default + TUI), Print (`-p`), JSON (`--mode json`), RPC (`--mode rpc`), SDK (Go API `xor.CreateSession()`). All Must-have except JSON (Should-have) and RPC (Should-have) | Xor makes all modes first-class CLI flags. Pi's JSON/RPC modes are lower priority. Xor adds Go SDK as distinct mode; Pi's embedding is npm-based | **Spec** |
| **CLI Interface** | cli | Flags (`--provider`, `--model`, etc.), `@files`, stdin pipe, env vars, session flags; extension flags (Nice-to-have) | Same flag set + `--verbose`, `--no-context-files`; `CLIFlags` struct in Go; session lifecycle flags (`-c`, `-r`, `--session`, `--fork`, `--no-session`) | Very similar. Xor formalizes into `CLIFlags` struct. Pi supports extension-registered flags (Nice-to-have); Xor doesn't address this | **Spec** |
| **Input Editor** | cli | `@` file ref (fuzzy), Tab path completion, Shift+Enter, Ctrl+V image paste, `!`/`!!`, Ctrl+G external editor, autocomplete providers (3x) | Same `@` fuzzy file ref, Tab completion, Shift+Enter, `!`/`!!` dual system, Ctrl+G external editor, `/` slash autocomplete; history (Up/Down) | **Near-identical.** Xor's `!`/`!!` is explicitly called out as same execution pipeline but different LLM-feed behavior. Xor adds history cycling (Up/Down) and state model (buffer, cursor, scroll) | **Spec** |
| **Output Display** | cli | Markdown rendering (Must-have); image rendering Kitty/iTerm2/Ghostty/WezTerm (Should-have); collapsible tool boxes (Should-have); thinking display (Should-have); diff highlighting (Should-have); footer data (Must-have); widgets/overlays/custom rendering (Nice-to-have) | Same markdown rendering (Must-have); image rendering demoted to **Nice-to-have**; same tool boxes + thinking display + diff highlighting + footer data. Adds status indicators header widgets | Xor demotes image rendering to Nice-to-have; adds status indicators above editor. Otherwise equivalent priority on core display features | **Spec** |
| **Configuration System** | cli | Global (`~/.xor/config.yaml`); Project (`.xor/config.yaml`); CLI overrides (flags > config > defaults); context files; model cycling config; setting groups | Same 4-layer override (defaults → global → project → CLI flags); same YAML format; same field schema; `contextFiles` block in config; `LoadConfig(cwd, flags)` function | **Near-identical** in structure. Both use YAML, 4 layers, same precedence order. Xor uses `xor` namespace; Pi uses `pi` | **Spec** |
| **Profile System** | cli | No explicit profile system | **Profile inheritance**: YAML profiles extend via `extends` field with deep-merge semantics. Stackable via `--profile default,hardened`. Single YAML unit bundles provider + sandbox + tools + extensions + compaction + UI config | **Xor NEW subsystem** — Pi has no equivalent. Profiles are xor's mechanism for packaging multi-concern configurations (provider, sandbox, tools, extensions) into a composable, inheritable unit | **Spec** |
| **Ship System** | cli | npm distribution (`npm install pi-coding-agent`); requires Node.js runtime | **`xor ship`**: 6-step pipeline (resolve profile → compile extensions → pull OCI images → generate code → compile binary → optional UPX). Produces a single statically-linked Go binary (~15MB macOS, ~45MB Linux with runsc). Embedding via `//go:embed` | **Xor NEW subsystem** — Pi's delivery is npm-based; Xor's is a self-contained appliance binary. `xor ship` compiles extensions + profile + runsc + rootfs into one binary. Pi needs Node.js; Xor needs nothing | **Spec** |
| **Theme System** | cli | 51 color tokens; JSON format; hot reload (Nice-to-have); dark/light built-in; 256-color fallback; truecolor (Must-have); variable references; HTML export colors | Same 51 tokens; same JSON format; same dark/light built-in; hot reload is **automatic** (no restart). Xor adds Go `Theme` struct with `Fg()`, `Bg()`, `Bold()`, `Dim()` render methods | Functionally equivalent. Xor makes hot reload automatic (via fsnotify) instead of Nice-to-have; drops HTML export colors | **Spec** |
| **Keybindings** | cli | Cursor/deletion/input/app/session/display/tree categories; custom JSON config | Same 6 categories; YAML-based customization (`domain.component.action` pattern); **priority-tagged** per binding (Must/Should/Nice); two-stage quit (Ctrl+C clear, Ctrl+C again quit); explicit tree navigation section | Xor adds priority-level design to keybindings (incremental rollout). Pi's custom keybindings are JSON-file; Xor's are YAML with domain path convention. Xor's Ctrl+C: twice-to-quit vs Pi's single | **Spec** |
| **Message Queue** | cli | Steering messages (queue during tool execution); follow-up messages (queue after agent finishes); `one-at-a-time` / `all` delivery modes; pending count tracking | Same steering (Enter while streaming) and follow-up (Alt+Enter); same delivery modes (default `one-at-a-time`); Escape restores queued messages to editor; Alt+Up pulls back for editing | **Near-identical.** Xor adds Escape/Alt+Up for message recovery — restoring queued messages to the editor for modification | **Spec** |
| **Auto-Retry** | cli | Transient error retry (529, 429, 5xx, connection errors); configurable attempts; abortable; `retry_start`/`retry_end` events | Same retry criteria; `maxAttempts: 3` default; exponential backoff (`baseDelayMs: 1000`, `maxDelayMs: 30000`); abortable via Escape; `RetryEvent` + `RetryResult` structs | Equivalent behavior. Xor makes the algorithm explicit (exponential backoff, caps) and adds typed event structs | **Spec** |

---

## 3. Cross-Cutting Architectural Differences

### 3.1 Go vs TypeScript Runtime

| Dimension | Pi (TypeScript/Node.js) | Xor (Go) | Impact |
|-----------|------------------------|----------|--------|
| Runtime dependency | Requires Node.js ≥ 18 | None — statically compiled binary | Xor runs anywhere; Pi needs Node installed |
| Distribution | npm package → `node_modules` | Single binary (scp/cp) | Xor is 1 file; Pi is npm tree + Node |
| Extension mechanism | Dynamic `require()` at runtime | Subprocess JSONL or WASM | Pi can hot-load scripts; Xor recompiles or spawns |
| Performance | V8 JIT, GC pauses | Native, goroutines, no GC pauses | Xor has predictable latency for tool execution |
| Ecosystem | npm (2M+ packages) | Go modules (fewer, more focused) | Pi has richer ecosystem; Xor is more curated |
| Cross-harness skills | Same standard | Same standard — harness-agnostic | Both support Agent Skills standard equally |

**Key insight:** Go gives xor a deployment advantage (single binary, zero deps) but costs it Pi's dynamic runtime extension capability. Xor compensates with compile-time + subprocess extension model, but loses the "edit a .ts file and it works" immediacy of Pi's approach.

### 3.2 Dynamic Extensions vs Compiled Subprocess Extensions

| Aspect | Pi (Dynamic TS API) | Xor (Subprocess JSONL) |
|--------|-------------------|----------------------|
| Extension authoring | Write a .ts file, import `pi` SDK, register tool/hook/command | Write a Go program, import `xor/extension/api`, call `api.Serve()` |
| Loading | `require()` at runtime | Agent spawns subprocess → JSONL handshake |
| Runtime modification | Edit file → hot reload via event hooks | Edit file → fsnotify → recompile → restart subprocess |
| Event system | 17 lifecycle hooks (session_start, turn_start, tool_call, etc.) | 4 hook types (before/after tool, agent lifecycle) — fewer but more focused |
| Inter-extension comms | `pi.events.emit/on` | Not supported in current spec |
| UI extension | `registerMessageRenderer()` + UI methods (select, confirm, input) | `render.Renderer` type — custom TUI rendering |
| Security | Full Node.js process access | Subprocess is isolated; can be sandboxed independently |

**Key insight:** Pi's extension model is richer (17 hooks, inter-extension events, UI methods) but ties the agent to Node.js's process model. Xor's subprocess model is simpler and more secure (each extension is its own binary, can be sandboxed, cannot crash the agent) but loses the "live coding" feel and inter-extension coordination.

### 3.3 Profile-Inheritance + Ship Model vs Pi Config

| Aspect | Pi Config Model | Xor Profile + Ship Model |
|--------|----------------|--------------------------|
| Unit of config | Single YAML file per scope (global/project) | Composable YAML profiles with `extends` + deep-merge |
| Configuration stacking | Single config, CLI overrides | Multiple profiles stacked via `--profile default,hardened,secure-coding` |
| Bundle granularity | Config is flat (all settings in one namespace) | Profile bundles provider + sandbox + tools + extensions + UI as one unit |
| Distribution | Requires Node.js + npm install | `xor ship` bakes profile into standalone binary |
| Use-case specialization | Manual config per project | Pre-built profiles for roles (dev, hardened, minimal) that compose |

**Key insight:** Profiles are xor's answer to the question "how do I pre-configure an agent for a specific role/security posture?" Pi's config is per-machine/per-project; xor's profiles are composable, inheritable units that can be shipped as standalone binaries. This is the **single most architecturally novel subsystem** xor adds vs Pi.

### 3.4 Plugin-Based Sandbox vs Delegated Sandbox

| Aspect | Pi Sandbox Model | Xor Sandbox Model |
|--------|-----------------|-------------------|
| Status | Delegated entirely to extensions | First-class subsystem with `SandboxProvider` interface |
| Architecture | Extension-based (remote ops, container extensions) | `SandboxRouter` + registered `SandboxProvider` extensions |
| Built-in providers | None | `local` (default, all platforms), `docker` (speculative), `gvisor` (speculative) |
| Capability system | None | Declared via `Capabilities` struct: Network, Writable, Platforms, Mounts, UserNamespace |
| Per-tool routing | Not supported | `tools.sandboxed` config array — route specific tools through specific sandbox |
| Provider selection | Not applicable | Profile-driven (`sandbox.provider`) — change at session startup |

**Key insight:** Xor treats sandbox as a **first-class architectural concern** with its own provider abstraction, capability declaration, and per-tool routing. Pi delegates sandboxing to extensions with no built-in model. This is one of the biggest architectural divergences and reflects xor's target audience (ops/DevOps, air-gapped servers) vs Pi's (developer workstations).

### 3.5 Default Plugin Collection vs Monolithic Built-ins

Both Pi and xor have the same 7 built-in tools (read, write, edit, bash, grep, find, ls). The difference is in how they're constructed:

| Aspect | Pi | Xor |
|--------|-----|-----|
| Tool construction | Inline object creation | Factory constructors (`NewReadTool(cwd, opts)`) |
| Bulk constructors | None | `CreateCodingTools()`, `CreateReadOnlyTools()`, `CreateAllTools()` |
| Operations abstraction | Direct fs calls | Pluggable operations interfaces (ReadOperations, WriteOperations, etc.) |
| Tool type system | Single tool object | Two-tier: `ToolDefinition` (rich, extension-facing) ↔ `AgentTool` (lean, runtime) |
| Override mechanism | `registerTool()` → dynamic replacement | Config-driven + operations plugin pattern |

**Key insight:** Xor's factory + operations interface pattern makes every tool's I/O substrate replaceable (swap from local FS to SSH to container sandbox) without changing the tool's logic. Pi's tools are simpler but harder to redirect to remote/hostile environments.

### 3.6 Config-Driven Tool Override vs Dynamic registerTool

| Aspect | Pi | Xor |
|--------|-----|-----|
| How tools are added | `pi.registerTool({name, execute, ...})` at runtime | Config YAML `tools.extensions` list; or extension handshake |
| How tools are replaced | `registerTool()` with same name overrides | `tools.builtin` exclude + `tools.extensions` add |
| When tools register | Agent startup (dynamic) | Config load time + extension handshake (semi-static) |
| Tool discovery | Extension scans directories | Config array + extension registry |
| Schema validation | TypeBox (runtime) | JSON Schema (via ToolDefinition.Parameters) |

**Key insight:** Pi's `registerTool()` is more immediate (call an API, get a tool). Xor's config-driven approach is more auditable (tools are declared in YAML, can be code-reviewed before merge) and deterministic (no runtime code injection). Pi's approach favors developer ergonomics; Xor's favors operational safety.

### 3.7 Explicit Agent State Machine vs Implicit Runtime

| Aspect | Pi | Xor |
|--------|-----|-----|
| States | Implicit (agent is running or not) | Explicit: `idle → thinking → executing → waiting → compacting → error` |
| State enforcement | No struct-level state tracking | `AgentState` typed enum; agent struct has `state` field |
| Clarity mode | Not formalized | `StateWaiting` — explicit waiting-for-user-input state |
| Error recovery | Catch-all error handling | `StateError` — distinct error state for diagnostics |
| Compaction awareness | Part of agent loop | `StateCompacting` — explicit compaction state |

**Key insight:** The explicit state machine makes xor's agent behavior predictable, testable, and debuggable. Each state can be entered, exited, logged, and recovered independently. Pi's implicit approach is simpler to implement but harder to reason about edge cases (mid-turn compaction, abort during tool execution, etc.).

### 3.8 Ship Pipeline vs npm Distribution

| Aspect | Pi (npm) | Xor (ship) |
|--------|---------|------------|
| Delivery | `npm install pi-coding-agent` | `xor ship` → single binary |
| Dependencies | Node.js + npm + node_modules | None |
| Size | Variable (npm tree) | ~15 MB (macOS), ~45 MB (Linux with sandbox) |
| Cross-platform | Via Node.js | Cross-compiled via GOOS/GOARCH |
| Sandbox | System tools / WSL2 | Embedded runsc + rootfs |
| Profile embedding | Not supported | `//go:embed profile.yaml` |
| Extension embedding | Installed via npm | Compiled + embedded via `//go:embed` |
| OCI images | Not embedded | Pulled via crane, cached, embedded |
| Updates | `npm update` | Re-ship binary |
| Air-gap | Install from cache or tarball | Single binary transfer |

**Key insight:** The ship pipeline is xor's answer to Pi's "requires Node.js" limitation. It's designed for environments where you cannot (or should not) install a JavaScript runtime: CI runners, Docker scratch images, Raspberry Pis, air-gapped servers, embedded systems. The trade-off is build complexity — the ship pipeline has 6 steps and requires Go toolchain — but the deployment artifact is trivially simple.

---

## 4. Modularity Scorecard

**Rating scale:**
- **1** = Monolithic (hard-coded, no replacement)
- **2** = Partial (some config, but core is fixed)
- **3** = Configurable (via config/params, not replaceable)
- **4** = Pluggable (can swap implementations via extension/plugin interface)
- **5** = Fully modular (can replace, compose, extend via standard interface)

### LLM Layer

| Subsystem | Pi Modularity | Xor Modularity | Notes |
|-----------|---------------|----------------|-------|
| Provider System | **4** (registerProvider API, 20+ providers, 4 API families) | **4** (Go Provider interface, Registry, config-driven custom providers) | Both score 4. Pi has broader provider selection; Xor has cleaner interface contract. Neither is 5 because custom providers are still constrained by the interface |
| Model System | **3** (model config in settings, overrides per model) | **4** (ModelRegistry with registry/pattern resolution, built-in list) | Xor's registry pattern and shorthand resolution gives it an edge. Pi's model config is config-driven but not registrable |
| Message Types & Streaming | **3** (implicit types, event-based streaming) | **4** (typed tagged union, channel-based streaming, discriminated StreamEvent) | Xor's explicit types make it more modular and provider-adaptable. Pi's types are implicit in event handlers |
| Thinking / Reasoning | **3** (built-in levels, per-model config) | **3** (same levels, per-provider budget YAML) | Equivalent. Both treat thinking as a built-in feature, not a pluggable one |

### Agent Layer

| Subsystem | Pi Modularity | Xor Modularity | Notes |
|-----------|---------------|----------------|-------|
| Agent Loop | **2** (implicit runtime, no formal states) | **4** (explicit state machine, typed states, SystemPrompt struct) | Xor's explicit state machine is substantially more modular — each state can be extended, tested, and recovered independently. Pi's implicit loop is simpler but tightly coupled |
| Tool System | **4** (registerTool API, tool allowlisting, TypeBox schema) | **5** (two-tier types, operations plugin interface, factory constructors, config override) | Xor's operations interface makes every tool's I/O pluggable at the interface level. Pi's registerTool is dynamic but tools are still monolithically implemented. Xor's operations pattern is genuinely fully modular |
| Session Management | **3** (JSONL tree format, standard commands) | **3** (same format, adds labels/bookmarks) | Near-identical. Both support the same tree structure and branching. Labels are minor addition |
| Compaction | **3** (auto/manual, structured summary, file tracking) | **3** (same features, adds cumulative FileOps) | Equivalent. Both have the same core mechanism. Xor's FileOps accumulation is minor improvement |
| Skill System | **5** (fully standard, cross-harness, progressive disclosure) | **5** (same standard, same progressive disclosure) | **Both score 5.** The Agent Skills standard is inherently modular and harness-agnostic. This is the most modular subsystem in both systems |
| Prompt Templates | **3** (Markdown snippets, positional args, 3 sources) | **3** (same format, same args, same sources) | Equivalent. Both implement the same spec |
| Context Files | **3** (walk-up discovery, replace/append semantics) | **3** (same discovery, same semantics, adds global AGENTS.md) | Near-identical |
| File Tracking | **2** (per-compaction arrays, cumulative) | **3** (named FileOps struct, accumulateFileOps function) | Xor's named type makes it more composable. Both are tied to compaction subsystem |
| Extension System | **4** (dynamic TS API, 17 hooks, UI methods, inter-extension events) | **4** (subprocess JSONL protocol, 5-phase lifecycle, hot reload, 4 extension types) | **Different approaches, same rating.** Pi's API is richer but Node.js-bound. Xor's subprocess model is more secure and isolateable but less integrated. Both are pluggable at the system level |
| Sandbox Integration | **1** (no built-in; delegated to extensions) | **4** (SandboxProvider interface, Router, 3 implementations, capability system) | **Biggest modularity gap.** Xor makes sandbox a first-class pluggable concern. Pi has no equivalent — sandboxing is entirely ad-hoc via extensions. This is xor's strongest modularity advantage |

### CLI Layer

| Subsystem | Pi Modularity | Xor Modularity | Notes |
|-----------|---------------|----------------|-------|
| Operation Modes | **3** (interactive primary, print, JSON/RPC deferred) | **4** (5 explicit modes, first-class flags, Go SDK mode) | Xor's mode system is more explicit and accessible. Pi's JSON/RPC modes are lower priority |
| CLI Interface | **3** (flag system, @files, pipe, env vars) | **3** (same features, CLIFlags struct) | Equivalent. Both have the same CLI surface |
| Input Editor | **3** (@ ref, Tab, Shift+Enter, !/!!, external editor, autocomplete) | **3** (same features + history cycling + state model) | Slightly richer in xor (history, state model) but functionally equivalent |
| Output Display | **4** (markdown, images, collapsible tools, diff, thinking, footer, widgets) | **3** (markdown, collapsible tools, diff, thinking, footer; images demoted) | Pi has richer display features. Xor demotes image rendering and doesn't spec widgets/overlays. Pi's ecosystem has more TUI polish |
| Configuration System | **4** (4-layer override, YAML, context files, groups) | **4** (same 4-layer override, same YAML, LoadConfig function) | **Equal.** Both have the same configuration architecture |
| Profile System | **1** (not present) | **5** (inheritance, deep-merge, stacking, bundles multi-concern units) | **Second biggest modularity gap.** Xor's profile system is a fully modular configuration composition system. Pi has nothing comparable |
| Ship System | **1** (not present; distribution is npm) | **5** (full build pipeline, go:embed of profile/extensions/runsc/rootfs, UPX compress) | **Third biggest modularity gap.** Xor's ship pipeline is a complete build-time modularity system. Pi's npm distribution is a package manager, not a modularity architecture |
| Theme System | **3** (51 tokens, JSON, hot reload, truecolor) | **3** (same tokens, auto hot reload, Go render methods) | Equivalent. Both support the same theme capability |
| Keybindings | **2** (built-in set, custom JSON config) | **3** (YAML customization, priority-tagged, domain path convention) | Xor's YAML domain path pattern and priority design makes keybinding management more modular |
| Message Queue | **2** (steering + follow-up, basic queue) | **3** (same + Escape/Alt+Up recovery, more detailed) | Slightly richer in xor but both are essentially configurable queue behaviors |
| Auto-Retry | **2** (built-in retry, configurable attempts) | **3** (exponential backoff, typed events, abortable via Escape) | Xor's explicit algorithm and typed events make it more configurable and extendable |

### Summary Scorecard

| Layer | Pi Average | Xor Average | Gap |
|-------|-----------|-------------|-----|
| **LLM Layer** | 3.25 | 3.75 | **+0.50** xor |
| **Agent Layer** | 3.00 | 3.80 | **+0.80** xor |
| **CLI Layer** | 2.55 | 3.45 | **+0.90** xor |
| **Overall** | **2.93** | **3.67** | **+0.74** xor |

**Key insight:** Xor's modularity advantage is largest in the CLI layer (+0.90), driven by three subsystems Pi doesn't have (Profile System, Ship System, Sandbox Integration). The agent layer advantage (+0.80) comes mainly from the explicit state machine, operations plugin pattern, and first-class sandbox. The LLM layer is closest (+0.50) because both systems share similar provider/model/reasoning abstractions.

Pi has **selective advantages** in Output Display (richer TUI, image rendering, widgets), Extension System API richness (17 hooks, inter-extension events), and ecosystem breadth (npm). But these advantages come at the cost of Node.js dependency and a more monolithic core.

---

## 5. Conclusions

### 5.1 What Xor Does Better (Modularity Advantages)

1. **Sandbox integration as a first-class concern** — The `SandboxProvider` interface, `SandboxRouter`, per-tool routing, and capability declaration make sandboxing genuinely pluggable. This is xor's strongest modularity differentiator from Pi.

2. **Profile inheritance + Ship pipeline** — Profiles with `extends` and deep-merge semantics, composable via stacking (`--profile default,hardened`), and shippable as standalone binaries via `xor ship`. Pi has no equivalent; this is the single most architecturally novel subsystem xor adds.

3. **Tool operations plugin pattern** — Every built-in tool's I/O is abstracted behind an operations interface (ReadOperations, BashOperations, etc.). Swap the implementation → tool works over SSH, in a container, or in a sandbox without changing the tool logic. Pi's tools are hard-coded to local fs.

4. **Explicit agent state machine** — Six typed states with recovery paths make the agent loop testable, debuggable, and extensible. Pi's implicit runtime is harder to reason about in edge cases.

5. **Two-tier tool type system** — `ToolDefinition` (rich, extension-facing) ↔ `AgentTool` (lean, runtime-facing) with a `wrapToolDefinition()` bridge. Clean separation of concerns between extension API surface and runtime execution.

6. **Go-native SDK embedding** — `xor.CreateSession()` + `session.Prompt()` as a first-class library embedding path. Pi's embedding is through npm packages and subprocess invocation, not a Go runtime API.

7. **Zero-dependency binary deployment** — The ship pipeline produces a single statically-linked binary with everything embedded (profile, extensions, runsc, rootfs). This enables use cases (CI, Docker scratch, air-gapped, embedded) that Pi cannot address without Node.js.

### 5.2 What Pi Does Better (Areas Xor Deprioritizes)

1. **Extension API richness** — Pi's 17 event hooks, `registerMessageRenderer()`, UI methods, and inter-extension events are significantly richer than xor's 4 extension types. Xor's subprocess model trades integration depth for security and isolation.

2. **TUI polish** — Pi has image rendering (Kitty/iTerm2/Ghostty/WezTerm), overlay components, widgets, custom footer, collapse animations, and keybinding hints. Xor's TUI is more utilitarian.

3. **Ecosystem integration** — npm provides 2M+ packages, auto-discovery of resources, version pinning, and transitive dependency resolution. Xor's package system is entirely deferred (Nice-to-have).

4. **Live extension development** — Edit a .ts file, save, and the extension is immediately active via event hooks. Xor's extensions require recompilation (though hot reload via fsnotify mitigates this).

5. **Session sharing** — Pi supports `/share` (GitHub gist) and `/export` (HTML). Xor defers both.

### 5.3 Development Priorities for Xor

**Must-address gaps (where Pi scores ≥1 point higher than xor):**

| Subsystem | Pi Score | Xor Score | Gap | Recommendation |
|-----------|----------|-----------|-----|----------------|
| Output Display | 4 | 3 | -1 | Add image rendering back to Should-have; prioritize collapsible tool UX |
| Extension System (API depth) | 4 | 4 | 0 | Different approaches, equal score. Consider adding event hooks via subprocess |
| Input Editor | 3 | 3 | 0 | Equivalent. Add image paste (Should-have) post-MVP |

**Near-term focus (xor advantages to harden):**

| Subsystem | Priority | Action |
|-----------|----------|--------|
| Sandbox Integration | **Critical** | Move from Draft to Spec; implement `local` provider; validate with >1 extension implementor |
| Profile System | **High** | Move from Spec to Implementation; test deep-merge edge cases |
| Ship Pipeline | **High** | Implement basic pipeline; validate cross-compilation for Linux ARM |
| Extension System | **High** | Document Go SDK (`api.Serve()`); create reference extension (perl one-liner tools) |
| Agent State Machine | **Medium** | Implement as Go const iota; test all 6 state transitions |
| Tool Operations Interfaces | **Medium** | Code-gen the 7 operations interfaces from tool factory signatures |

**Deferred (intentionally ≤ Pi or explicit exclusion):**

| Feature | Rationale |
|---------|-----------|
| Image rendering | Demoted to Nice-to-have; TUI polish is lower priority than core functionality |
| Package system | Deferred until extension system is settled — premature optimization |
| Inter-extension events | Low priority; subprocess model makes this expensive |
| Overlay components | Not in near-term scope; simple modal is sufficient for MVP |
| Session sharing (gist) | Low priority; can be added as an extension later |

### 5.4 Architectural Bottom Line

**Pi is a developer tool built for a developer ecosystem.** Its modularity comes from the Node.js runtime's dynamic require/load model, npm's package management, and a rich TypeScript SDK with 17 hooks and runtime API surface. It's modular in the way a well-designed application framework is modular — through APIs, callbacks, and dependency injection at runtime.

**Xor is an appliance built for operational environments.** Its modularity comes from compilation boundaries — the three-layer Go module separation, subprocess extension protocol, `//go:embed` compile-time assembly, and profile-inheritance composition. It's modular in the way a well-designed Unix tool is modular — through composable configuration, process isolation, and clean interface contracts.

**The two are not in conflict.** Xor's design choices are deliberate adaptations for its target environment (Go runtime, standalone binary, ops/DevOps audience, air-gapped deployment). The areas where xor scores lower on the modularity scorecard (Output Display, Extension API depth) are areas where xor explicitly chose operational simplicity over developer experience richness. The areas where xor scores higher (Sandbox Integration, Profile System, Ship System, Tool Operations Interfaces) are areas where xor identified architectural gaps in Pi's design and addressed them as first-class subsystems.

The net result is a system that is **more modular at the architectural level** (explicit interfaces, testable state machine, pluggable I/O, composable profiles, compile-time assembly) while **less rich at the API surface level** (fewer hooks, no inter-extension events, simpler TUI). This is the right trade-off for xor's mission.
