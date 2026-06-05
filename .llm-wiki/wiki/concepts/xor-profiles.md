---
type: concept
status: draft
created: 2026-06-02
layer: cli
parent: xor-cli
---

# xor-cli: Profiles

**Layer:** [[xor-cli]] (CLI Layer)
**Source:** LLM Week brainstorm 2026-06-02

Profiles are named bundles of configuration that govern an agent session. They encapsulate sandbox settings, tool configuration, extensions, provider selection, and UI preferences into a single selectable unit.

> **Phase 12 (Ship) feature** — The profile system is part of the Ship pipeline. For now, `config.yaml` is the main configuration interface. Profiles will become the primary unit of configuration when `xor ship` is implemented. The inheritance and deep-merge design documented here is preserved for that future implementation.

## Concept

A profile is the **identity of a Xor binary**. When you ship a binary, you ship a profile baked into it. During development, you can select profiles at startup:

```bash
xor --profile secure-coding
xor --profile data-science
xor --profile default
```

The binary ships with a **built-in default profile**. User-created profiles live in `~/.xor/profiles/`.

## Model Resolution

The `--model` flag supports:
- `provider/model-id` — select model from a specific provider
- `model-id:thinking-level` — shorthand to set both model and thinking level (e.g., `deepseek:high`)
- Glob patterns — `*coder*` matches any model ID containing "coder"

`--provider` flag selects provider independently of model. When both are specified, model's provider prefix takes precedence.

## Profile Format

```yaml
# ~/.xor/profiles/secure-coding.yaml
name: secure-coding
description: "Hardened profile for security-sensitive development"
extends: default              # ← profile inheritance

provider:
  name: opencodego
  model: deepseek-v4-flash
  thinking: medium

sandbox:
  provider: gvisor              # plugin-based sandbox provider
  config:
    timeout: 30
    network: none
    writable: false
    rootfs: "alpine:latest"
  policy: deny-all            # only allowlisted tools

tools:
  builtin:                    # which built-in tools are available
    - read
    - write
    - edit
    - grep
    - find
  sandboxed:                  # tools that always run inside the sandbox
    - bash
  extensions:                 # extensions to load
    - code-review
    - vuln-scan

extensions:
  code-review:                # extension-specific config
    autoReload: true
  vuln-scan:
    severity: critical

session:
  autoSave: true
  dir: "~/.xor/sessions"

ui:
  theme: "dark-monokai"
  toolsExpanded: false
```

## Profile Inheritance

Profiles can extend other profiles using the `extends` field. Resolution is deep-merge:

```yaml
# default.yaml (ships with Xor)
name: default
sandbox:
  provider: local               # no isolation by default
  config:
    network: full
tools:
  builtin: [read, write, edit, bash, grep, find, ls]
ui:
  theme: default

# hardened.yaml
name: hardened
extends: default
sandbox:
  provider: gvisor        # overrides default's provider
  config:
    network: none          # adds network restriction
    writable: false
# tools.builtin and ui.theme inherited from default

# secure-coding.yaml
name: secure-coding
extends: hardened
tools:
  builtin: [read, write, edit, grep, find]  # narrows further (removes bash from direct access)
  extensions: [code-review]                  # adds extension
```

**Merge rules:**
- Scalars: child wins
- Lists: child replaces parent (no auto-merge — explicit)
- Maps: deep-merged, child keys win

Users can layer multiple profiles at runtime:

```bash
xor --profile default,hardened,secure-coding
```

Resolution order: left-to-right, each profile's settings merge on top of the previous. The `name` field from the rightmost profile becomes the effective name.

## Profile Storage

| Scope | Path | Priority |
|-------|------|----------|
| Built-in | Compiled into binary via `//go:embed` | Lowest |
| Global user | `~/.xor/profiles/*.yaml` | Medium |
| Project | `.xor/profiles/*.yaml` | Highest |
| CLI flag | `--profile` selection | Runtime |

## Profile-Aware Binary

When `xor ship` creates a binary, it embeds a specific profile as the **default** along with extension binaries and the sandbox runtime. That binary behaves as if that profile was always selected:

```bash
# Ship a binary with secure-coding as the default
xor ship --profile secure-coding --output ./my-agent

# On another machine, running it uses secure-coding profile
./my-agent "analyze this codebase"
# Equivalent to: xor --profile secure-coding "analyze this codebase"
```

The shipped binary still allows `--profile` to select a different profile from disk, but the embedded profile is the default if none is specified. Sandbox providers (local, docker, gvisor) are bundled as extensions alongside the profile at ship time.

## Default Profile

Every Xor binary ships with a `default` profile that provides sensible defaults:

```yaml
name: default
description: "Default Xor agent profile"

provider:
  name: opencodego
  model: deepseek-v4-flash
  thinking: medium

sandbox:
  provider: local               # plugin-based sandbox; 'local' = no isolation
  config:
    timeout: 30
    network: full

tools:
  builtin: [read, write, edit, bash, grep, find, ls]
  sandboxed: [bash]

session:
  autoSave: true
  dir: "~/.xor/sessions"

compaction:
  enabled: true
  reserveTokens: 16384
  keepRecentTokens: 20000
```

## Commands

| Command | Action |
|---------|--------|
| `xor --profile <name>` | Start session with profile |
| `xor --profile <a>,<b>` | Composite profile (layered) |
| `xor ship --profile <name>` | Build binary with baked-in profile |
| `xor --list-profiles` | List available profiles |

## References

- [[xor-ship-system]]
- [[xor-extension-system]]
- [[xor-plugin-sandbox-provider]]
- [[xor-sandbox-integration]]
- [[xor-configuration]]
- [[xor-cli-modes]]
