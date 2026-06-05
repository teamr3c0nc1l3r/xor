---
type: concept
status: draft
created: 2026-05-29
layer: cli
parent: xor-cli
---

# xor-cli: Configuration System

**Layer:** [[xor-cli]] (CLI Layer)
**Source:** [[pi-feature-spec]] §18 — Configuration System

Configuration is read from three layers, with each overriding the previous: defaults → project config → global config → CLI flags.

## Config Layers

| Layer | File | Overrides |
|-------|------|-----------|
| Built-in defaults | compiled-in | — |
| Global | `~/.xor/config.yaml` | Defaults |
| Project | `.xor/config.yaml` | Global |
| CLI flags | passed at startup | Everything |

## Config Format (YAML)

```yaml
# Primary provider
provider: opencodego
model: deepseek-v4-flash

# API key (env var fallback: OPENCODE_GO_API_KEY, XOR_OPENCODE_KEY)
apiKey: ""

# Thinking / reasoning
thinking: medium          # none | low | medium | high
budgetTokens: 0           # 0 = use default for level

# Sessions
session:
  dir: "~/.xor/sessions"
  autoSave: true

# Agent parameters
agent:
  maxTokens: 16384
  temperature: 0.0        # 0 = deterministic
  verbose: false

# Compaction
compaction:
  enabled: true
  reserveTokens: 16384
  keepRecentTokens: 20000

# UI
theme: dark
toolsExpanded: false
treeFilterMode: default

# Profile (optional — inherited profiles)
profile: ""

# Provider overrides / custom providers
providers:
  opencodego:
    baseUrl: "https://opencode.ai/zen/go/v1"
    apiKey: "${OPENCODE_GO_API_KEY}"
  custom-openai-compat:
    baseUrl: "https://api.example.com/v1"
    apiKey: "${EXAMPLE_KEY}"
    apiType: openai           # openai | anthropic
    models:                   # optional model list override
      - "my-custom-model-7b"
      - "my-custom-model-70b"
    headers:
      X-Custom: "$CUSTOM_HEADER"
    compat:                   # provider-specific behavior flags
      supportsDeveloperRole: false
      supportsReasoningEffort: false
      thinkingFormat: openai
    modelOverrides:           # fine-tune model metadata
      my-custom-model-70b:
        maxTokens: 32768
        supportsThinking: true
        supportsTools: true
        cost:
          input: 1.5
          output: 7.5
```

### Field Reference

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `provider` | string | `"opencodego"` | Default provider name (factory key) |
| `model` | string | `"deepseek-v4-flash"` | Default model ID |
| `thinking` | string | `"medium"` | Thinking level: `none`, `low`, `medium`, `high` |
| `budgetTokens` | int | `0` | Thinking token budget override (0 = level default) |
| `apiKey` | string | `""` | Provider API key (env var fallback) |
| `session.dir` | string | `"~/.xor/sessions"` | Session storage directory |
| `session.autoSave` | bool | `true` | Auto-save sessions on completion |
| `agent.maxTokens` | int | `16384` | Max tokens per LLM call |
| `agent.temperature` | float | `0.0` | Sampling temperature |
| `agent.verbose` | bool | `false` | Enable verbose agent logging |
| `compaction.enabled` | bool | `true` | Enable session compaction |
| `compaction.reserveTokens` | int | `16384` | Tokens reserved after compaction |
| `compaction.keepRecentTokens` | int | `20000` | Tokens preserved from recent turns |
| `theme` | string | `"dark"` | UI theme name |
| `toolsExpanded` | bool | `false` | Expand tool panels by default |
| `treeFilterMode` | string | `"default"` | File tree filter mode |
| `profile` | string | `""` | Name of inherited profile |
| `providers` | object | `{}` | Provider overrides (see below) |

## Value Resolution

Config values support environment variable interpolation and command execution.

| Form | Behavior | Example |
|------|----------|---------|
| `$ENV_VAR` | Environment variable value | `apiKey: "$OPENCODE_GO_API_KEY"` |
| `${ENV_VAR}` | Explicit-bounds env var | `apiKey: "${KEY_PREFIX}_${KEY_SUFFIX}"` |
| `!command` | Execute shell command, capture stdout | `apiKey: "!op read 'op://vault/item/credential'"` |
| `$$` | Literal `$` | `apiKey: "$$literal-dollar"` |
| `$!` | Literal `!` | `apiKey: "$!literal-bang"` |
| literal | Used directly | `apiKey: "sk-opencode-..."` |

Resolution is recursive: `${${ENV_PREFIX}_API_KEY}` first resolves ENV_PREFIX, then the combined variable. If an environment variable is not set, the literal `${VAR_NAME}` string is preserved (safe for values that intentionally contain `$`).

### Credential Resolution Chain

When resolving credentials for a provider, xor checks sources in order (first match wins):

1. `--api-key` CLI flag
2. `~/.xor/auth.json` entry for the provider
3. Provider-specific environment variables (e.g. `OPENCODE_GO_API_KEY`, `XOR_OPENCODE_KEY`, `OPENAI_API_KEY`)
4. `apiKey` field in the provider's config block
5. Top-level `apiKey` field in config.yaml

For the built-in OpenCode Go provider, the env vars checked are:
- `OPENCODE_GO_API_KEY` (primary)
- `XOR_OPENCODE_KEY` (fallback)

See `xor-llm/opencodego/env.go` for exact env var names per provider.

## Tilde Expansion

Paths starting with `~/` or `~` are expanded to the user's home directory.
Resolution bases:
- Global config paths resolve relative to `~/.xor/`
- Project config paths resolve relative to `.xor/`

## Config Validation

On load, xor validates:
- **YAML parseability** — syntax errors → load failure with file + line info
- **Known top-level keys** — unknown keys → warning (not failure; allows forward-compatibility)
- **Provider names** — must match a registered factory name or be a valid custom-provider identifier (alphanumeric + hyphens). Invalid names like empty string, spaces, or special characters → load failure with explanation
- **Model IDs** — format check (non-empty string); existence validated at runtime against the provider's model list
- **API keys** — presence validated only at connection time (not on load). Missing keys produce a clear error message with the expected env var name
- **Path fields** (`session.dir`) — tilde expanded; directory existence not enforced on load (created at first use)
- **Integer ranges** — `maxTokens > 0`, `compaction.reserveTokens ≥ 1024`, `budgetTokens ≥ 0`
- **Thinking level** — must be one of: `none`, `low`, `medium`, `high` (case-insensitive)
- **Temperature** — must be in range [0.0, 2.0] (float)

Validation failures produce actionable messages:
```
xor: config error: line 12: unknown provider "invalid name!" — provider names must match ^[a-zA-Z0-9][a-zA-Z0-9_-]*$
```

## Custom Providers (`providers` block)

The `providers` map allows configuring any OpenAI-compatible or Anthropic-compatible provider:

```yaml
providers:
  my-proxy:
    baseUrl: "https://my-gateway.example.com/v1"   # required
    apiKey: "${MY_GATEWAY_KEY}"                    # optional (see credential chain)
    apiType: openai                                 # "openai" (default) or "anthropic"
    models:                                         # optional model whitelist
      - "gpt-4o"
      - "claude-sonnet-4"
    headers:                                        # custom HTTP headers
      X-Org-ID: "my-org"
    compat:                                         # feature flags
      supportsDeveloperRole: false
      supportsReasoningEffort: false
      thinkingFormat: openai                        # "openai", "anthropic", or "none"
    modelOverrides:
      gpt-4o:
        maxTokens: 16384
        cost:
          input: 2.50
          output: 10.00
```

| Field | Type | Description |
|-------|------|-------------|
| `baseUrl` | string | API endpoint URL (required) |
| `apiKey` | string | API key or `$ENV_VAR` reference |
| `apiType` | string | API protocol: `"openai"` (default) or `"anthropic"` |
| `models` | string[] | Optional whitelist of model IDs for this provider |
| `headers` | object | Custom HTTP headers sent with every request |
| `compat.supportsDeveloperRole` | bool | Developer/system message support |
| `compat.supportsReasoningEffort` | bool | Reasoning effort tuning support |
| `compat.thinkingFormat` | string | Thinking block format (`"openai"`, `"anthropic"`, `"none"`) |
| `modelOverrides.<id>.maxTokens` | int | Override model's max output tokens |
| `modelOverrides.<id>.cost.input` | float | Cost per million input tokens (USD) |
| `modelOverrides.<id>.cost.output` | float | Cost per million output tokens (USD) |

## Hot-Reload

- `/reload` command: reloads config.yaml, profiles, extensions, skills, keybindings
- Model configuration re-read on `/model` open or model switch
- Theme files: hot-reload on save (watch support)

## CLI Flags

| Flag | Default | Description |
|------|---------|-------------|
| `-p` | `""` | Prompt text (first positional arg fallback) |
| `-model` | `"deepseek-v4-flash"` | Model ID to use |
| `-verbose` | `false` | Enable verbose agent logging |
| `-v` | `false` | Show version and exit |
| `-list-models` | `false` | List available models from all configured providers and exit |

When `-list-models` is used, xor queries each configured provider's model list and prints a formatted table:
```
$ xor -list-models
Provider    Model ID                  Max Tokens  Thinking  Tools
opencodego  deepseek-v4-flash          8192       ✗         ✓
opencodego  deepseek-v4                 8192       ✗         ✓
opencodego  qwen-coder-plus            8192       ✓         ✓
```

## Config Command Reference

- `xor config` — top-level config management command with subcommands:
  - `xor config get <key>` — print the resolved value of a config key (e.g. `xor config get provider` → `opencodego`)
  - `xor config set <key> <value>` — update a config key in the active config file (e.g. `xor config set model deepseek-v4`)
  - `xor config list` — print all resolved config values as a flat `key = value` listing
  - `xor config path` — print the active config file path
  - `xor config edit` — open the active config file in `$EDITOR`
- `/settings` — interactive TUI for common settings (provider, model, thinking, theme)
- `/reload` — hot-reload config.yaml, profiles, extensions, skills, keybindings

## Config Resolution

Config is loaded via the following process:

1. Start with compiled-in defaults
2. Load global config from `~/.xor/config.yaml`
3. Load project config from `.xor/config.yaml` (relative to cwd or project root)
4. Apply CLI flag overrides

### Config Struct (Go)

```go
// Config is the top-level configuration for xor mapped from YAML.
type Config struct {
    // Primary provider and model
    Provider      string                       `yaml:"provider"`
    Model         string                       `yaml:"model"`

    // Thinking
    Thinking      string                       `yaml:"thinking"`
    BudgetTokens  int                          `yaml:"budgetTokens"`

    // Credentials (env var fallback chain per provider)
    APIKey        string                       `yaml:"apiKey"`

    // Sub-configs
    Session       SessionConfig                `yaml:"session"`
    Agent         AgentConfig                  `yaml:"agent"`
    Compaction    CompactionConfig             `yaml:"compaction"`

    // UI
    Theme         string                       `yaml:"theme"`
    ToolsExpanded bool                         `yaml:"toolsExpanded"`
    TreeFilterMode string                      `yaml:"treeFilterMode"`

    // Profile
    Profile       string                       `yaml:"profile"`

    // Provider overrides (custom providers, per-provider settings)
    Providers     map[string]ProviderConfig    `yaml:"providers"`
}

type SessionConfig struct {
    Dir       string `yaml:"dir"`
    AutoSave  bool   `yaml:"autoSave"`
}

type AgentConfig struct {
    MaxTokens   int     `yaml:"maxTokens"`
    Temperature float64 `yaml:"temperature"`
    Verbose     bool    `yaml:"verbose"`
}

type CompactionConfig struct {
    Enabled          bool `yaml:"enabled"`
    ReserveTokens    int  `yaml:"reserveTokens"`
    KeepRecentTokens int  `yaml:"keepRecentTokens"`
}

type ProviderConfig struct {
    APIKey    string `yaml:"apiKey"`
    BaseURL   string `yaml:"baseUrl"`
    APIType   string `yaml:"apiType"`          // "openai" or "anthropic"
    Models    []string          `yaml:"models,omitempty"`
    Headers   map[string]string `yaml:"headers,omitempty"`
    Compat    *CompatConfig     `yaml:"compat,omitempty"`
    Overrides *ModelOverrides   `yaml:"modelOverrides,omitempty"`
}

func LoadConfig(cwd string, flags *CLIFlags) (*Config, error) {
    // 1. Start with defaults
    // 2. Load ~/.xor/config.yaml
    // 3. Load .xor/config.yaml (project)
    // 4. Apply CLI flag overrides
}
```

The `ProviderConfig` struct maps 1:1 to the YAML `providers` block entries. See `xor/xor-llm/provider.go` for the canonical implementation.

### Merge Rules

Nested objects are deep-merged:

```yaml
# ~/.xor/config.yaml
compaction:
  enabled: true
  reserveTokens: 16384

# .xor/config.yaml (project)
compaction:
  reserveTokens: 8192

# Result
compaction:
  enabled: true
  reserveTokens: 8192
```

Scalars: child wins. Lists: child replaces parent (no auto-merge).

## Auth File

`~/.xor/auth.json` stores credentials outside of config.yaml:

```json
{
  "opencodego": { "type": "api_key", "key": "$OPENCODE_GO_API_KEY" },
  "openai": { "type": "api_key", "key": "$OPENAI_API_KEY" }
}
```

Created with `0600` permissions. Auth file credentials take priority over environment variables but are superseded by the `--api-key` CLI flag.

## References

- [[pi-feature-spec]] §18
- [[xor-cli-interface]]
- [[xor-llm-provider-system]]
- [[xor-compaction]]
- [[xor-profiles]]
- [[xor-ship-system]]
- [[gap-analysis-pi-config-vs-xor]]
