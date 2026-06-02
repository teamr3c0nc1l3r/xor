---
type: concept
status: draft
created: 2026-05-29
layer: cli
parent: caloric-cli
---

# caloric-cli: Configuration System

**Layer:** [[caloric-cli]] (CLI Layer)
**Source:** [[pi-feature-spec]] §18 — Configuration System

Configuration is read from three layers, with each overriding the previous: defaults → project config → global config → CLI flags.

## Config Layers

| Layer | File | Overrides |
|-------|------|-----------|
| Built-in defaults | compiled-in | — |
| Global | `~/.caloric/config.yaml` | Defaults |
| Project | `.caloric/config.yaml` | Global |
| CLI flags | passed at startup | Everything |

## Config Format (YAML)

```yaml
# Provider
provider: anthropic
model: claude-sonnet-4
thinking: medium
apiKey: ""                    # env var fallback

# Sessions
session:
  dir: "~/.caloric/sessions"
  autoSave: true

# Compaction
compaction:
  enabled: true
  reserveTokens: 16384
  keepRecentTokens: 20000

# Agent
agent:
  maxTokens: 16384
  temperature: 0

# UI
theme: dark
toolsExpanded: false
treeFilterMode: default

# Provider overrides
providers:
  anthropic:
    baseUrl: ""
    apiKey: ""
  custom-proxy:
    baseUrl: "https://proxy.example.com"
    apiKey: "${PROXY_KEY}"
    api: anthropic-messages
```

## Config Resolution

```go
type Config struct {
    Provider    string        `yaml:"provider"`
    Model       string        `yaml:"model"`
    Thinking    string        `yaml:"thinking"`
    APIKey      string        `yaml:"apiKey"`
    Session     SessionConfig `yaml:"session"`
    Compaction  CompactionConfig `yaml:"compaction"`
    Agent       AgentConfig   `yaml:"agent"`
    Theme       string        `yaml:"theme"`
    Providers   map[string]ProviderConfig `yaml:"providers"`
}

func LoadConfig(cwd string, flags *CLIFlags) (*Config, error) {
    // 1. Start with defaults
    // 2. Load ~/.caloric/config.yaml
    // 3. Load .caloric/config.yaml (project)
    // 4. Apply CLI flag overrides
}
```

## References

- [[pi-feature-spec]] §18
- [[caloric-cli-interface]]
- [[caloric-llm-provider-system]]
- [[caloric-compaction]]
