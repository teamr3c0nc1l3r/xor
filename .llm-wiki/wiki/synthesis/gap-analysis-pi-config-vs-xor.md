---
type: synthesis
status: draft
created: 2026-06-04
layer: cli
parent: xor-cli
---

# Gap Analysis: Pi Configuration System vs XOR Specs

**Context:** Comparing [[pi-feature-spec]] §18 (Configuration System), settings.md, providers.md, models.md, packages.md, usage.md against [[xor-configuration]], [[xor-profiles]], and [[xor-impl-config-profiles]].

## 1. Env Var Interpolation

| Aspect | Pi | XOR | Gap |
|--------|----|-----|-----|
| Environment vars | `$ENV_VAR`, `${ENV_VAR}` in auth.json apiKey, models.json apiKey/headers, custom-provider config values | Only `${PROXY_KEY}` in a config YAML comment example | **Gap** - XOR doesn't specify env var resolution as a system-wide feature |
| Shell command execution | `!command` runs command and captures stdout (cached for process lifetime). `$$` escapes to literal `$`, `$!` escapes to literal `!` | Not mentioned | **Missing** |
| Fallback chain | CLI `--api-key` > `auth.json` key > environment variable > models.json key | Only `apiKey: ""` with env var fallback | **Gap** - XOR needs a credential resolution order |
| Scope | `auth.json`, `models.json`, extension provider config, custom header values | Not specified | **Missing** |

## 2. Provider-Specific Config Options

| Aspect | Pi | XOR | Gap |
|--------|----|-----|-----|
| Provider config format | Full `ProviderConfig` object in models.json: `baseUrl`, `apiKey`, `headers`, `api`, `models`, `modelOverrides`, `authHeader`, `compat` | `providers` map with `baseUrl`, `apiKey` only | **Gap** - XOR lacks `compat`, `modelOverrides`, `headers`, `authHeader` |
| Compat system | Per-provider & per-model `compat` with 20+ fields for provider-specific quirks (thinkingFormat, cacheControlFormat, supportsDeveloperRole, etc.) | Not mentioned | **Missing** |
| Thinking level map | Per-model `thinkingLevelMap` maps pi levels to provider values; `null` marks unsupported | Not mentioned | **Missing** |
| Model overrides | `modelOverrides` per provider: customize built-in models without replacing full model list | Not mentioned | **Missing** |
| API adapter types | `anthropic-messages`, `openai-completions`, `openai-responses`, `google-generative-ai`, `google-vertex`, `bedrock-converse-stream`, `mistral-conversations`, `azure-openai-responses`, `openai-codex-responses` | Not mentioned | **Gap** - XOR needs API adapter abstraction |
| Custom streaming | `streamSimple` function via extensions for non-standard APIs | Not mentioned | **Nice-to-have** |
| OAuth support | Full OAuth login flow via `/login`, `refreshToken`, `getApiKey`, `modifyModels` | Not mentioned | **Should-have** |
| Auth file | `~/.pi/agent/auth.json` with per-provider entries, `0600` permissions, auto-refresh OAuth tokens | Not mentioned | **Missing** |

## 3. Tilde Expansion

| Aspect | Pi | XOR | Gap |
|--------|----|-----|-----|
| `~` expansion | Explicitly supported: "Absolute paths and `~` are supported" in settings.md. `sessionDir` "accepts absolute or relative paths, plus `~`" | Uses `~/.xor/...` in examples but no tilde expansion spec | **Gap** - XOR uses tilde paths but doesn't specify expansion behavior |
| Resolution base | Global paths resolve relative to `~/.pi/agent`; project paths relative to `.pi` | Not specified | **Gap** - XOR should specify path resolution base |

## 4. Config Command

| Aspect | Pi | XOR | Gap |
|--------|----|-----|-----|
| Interactive config | `/settings` command opens TUI for thinking level, theme, message delivery, transport | Not mentioned | **Missing** |
| CLI config | `pi config` enables/disables package resources (extensions, skills, prompts, themes) | Not mentioned | **Missing** |
| Package management | `pi install/remove/update/list` for npm/git/local packages | Not mentioned | **Should-have** |
| Model selector | `/model` opens model picker | Not mentioned | **Missing** |

## 5. Config Validation

| Aspect | Pi | XOR | Gap |
|--------|----|-----|-----|
| Load-time validation | Settings validated on load; malformed files produce errors | Not mentioned | **Gap** - XOR needs validation spec |
| Schema validation | settings.json validated against known fields; unknown fields handled gracefully | Not mentioned | **Gap** |
| Context file validation | AGENTS.md/CLAUDE.md discovery, SYSTEM.md/APPEND_SYSTEM.md loading | Not mentioned | **Gap** |
| Credential validation | Missing API keys detected at provider selection time | Not mentioned | **Gap** |

## 6. `--model` Flag vs config.model

| Aspect | Pi | XOR | Gap |
|--------|----|-----|-----|
| Model resolution | `--model` supports `provider/id`, `:thinking-level` suffixes, glob patterns | `--model` flag in CLI spec but no resolution details | **Gap** - XOR needs `provider/id` and thinking-level suffix |
| Provider override | `--provider` flag selects provider independent of model | Same | OK |
| Flag precedence | CLI flags > settings > defaults | Same | OK |
| Model cycling | `--models` / `enabledModels` for Ctrl+P cycling with glob patterns | Not mentioned | **Gap** |
| Model listing | `--list-models [search]` CLI listing | `--list-models` mentioned in xor-profiles but not in xor-configuration | **Minor gap** |
| Thinking shorthand | `--model sonnet:high` sets both model and thinking level | Not mentioned | **Gap** |

## 7. Hot-Reloading

| Aspect | Pi | XOR | Gap |
|--------|----|-----|-----|
| Config reload | `/reload` loads settings.json, keybindings.json, extensions, skills, prompts, context files | Not mentioned | **Missing** |
| Model reload | models.json re-read each time `/model` is opened. "Edit during session; no restart needed" | Not mentioned | **Missing** |
| Theme hot-reload | "Edit theme file → instant apply" | Not mentioned | **Nice-to-have** |
| Extension reload | `/reload` re-registers all extensions | Not mentioned | **Nice-to-have** |

## Additional Findings

### Config Merge Strategy
Pi uses **deep-merge** for nested objects (documented in settings.md with compaction example). XOR's xor-profiles.md specifies deep-merge for maps but lists "child replaces parent" for lists. Pi doesn't document list merge strategy explicitly. XOR should clarify whether lists are replaced or merged.

### Config Scopes (Beyond Layers)
Pi has a richer scope model:

| Pi Scope | XOR Equivalent |
|----------|---------------|
| `~/.pi/agent/settings.json` (global) | `~/.xor/config.yaml` (global) |
| `.pi/settings.json` (project) | `.xor/config.yaml` (project) |
| `~/.pi/agent/models.json` (custom providers) | Not covered |
| `~/.pi/agent/auth.json` (credentials) | Not covered |
| `.pi/SYSTEM.md` (system prompt) | `AGENTS.md` / `SYSTEM.md` |
| `.pi/keybindings.json` (keyboard) | Not covered |
| `~/.pi/agent/profiles/` | `~/.xor/profiles/` (OK) |

### Resource Loading
Pi uses `packages` in settings.json to declare extensions, skills, prompts, and themes from npm/git/local sources. XOR's profile system has `extensions` in profiles but no package management or resource loading via config.

### CLI Resource Flags
Pi provides `--extension`, `--skill`, `--prompt-template`, `--theme` flags and corresponding `--no-*` flags for per-run resource overrides. XOR doesn't mention resource CLI flags.

## Priority Recommendations

| # | Fix | Priority | Spec to Update |
|---|-----|----------|---------------|
| 1 | Add env var interpolation spec (`$VAR`, `${VAR}`, `!command`) to xor-configuration | Must-have | xor-configuration |
| 2 | Add credential resolution chain (flag > auth file > env var > config key) | Must-have | xor-configuration |
| 3 | Add tilde expansion and path resolution spec | Must-have | xor-configuration |
| 4 | Add `compat` system for provider-specific quirks | Should-have | xor-profiles / xor-llm-provider-system |
| 5 | Add `thinkingLevelMap` per-model | Should-have | xor-llm-provider-system |
| 6 | Add model resolution: `provider/id`, `:thinking-level` suffix | Must-have | xor-cli-interface |
| 7 | Add hot-reload via `/reload` or equivalent | Should-have | xor-configuration |
| 8 | Add config validation spec | Should-have | xor-configuration |
| 9 | Add auth file concept (`~/.xor/auth.json`) | Must-have | xor-configuration |
| 10 | Add `/settings` or `xor config` command | Nice-to-have | xor-cli-interface |

## References

- [[pi-feature-spec]] §18 — Configuration System
- [[xor-configuration]] — Current XOR config spec
- [[xor-profiles]] — Current XOR profiles spec
- [[xor-impl-config-profiles]] — Implementation plan
- Pi `settings.md` — Full setting reference
- Pi `providers.md` — API key resolution
- Pi `models.md` — Custom providers and models
- Pi `usage.md` — CLI reference
- Pi `packages.md` — Package management
