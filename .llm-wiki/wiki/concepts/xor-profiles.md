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

## Concept

A profile is the **identity of a Xor binary**. When you ship a binary, you ship a profile baked into it. During development, you can select profiles at startup:

```bash
xor --profile secure-coding
xor --profile data-science
xor --profile default
```

The binary ships with a **built-in default profile**. User-created profiles live in `~/.xor/profiles/`.

## Profile Format

```yaml
# ~/.xor/profiles/secure-coding.yaml
name: secure-coding
description: "Hardened profile for security-sensitive development"
extends: default              # ← profile inheritance

provider:
  name: anthropic
  model: claude-sonnet-4
  thinking: medium

sandbox:
  mode: gvisor
  defaultImage: "alpine:latest"
  network: none
  writable: false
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
  mode: none
tools:
  builtin: [read, write, edit, bash, grep, find, ls]
ui:
  theme: default

# hardened.yaml
name: hardened
extends: default
sandbox:
  mode: gvisor           # overrides default's mode
  network: none           # adds network restriction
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

When `xor ship` creates a binary, it embeds a specific profile as the **default**. That binary behaves as if that profile was always selected:

```bash
# Ship a binary with secure-coding as the default
xor ship --profile secure-coding --output ./my-agent

# On another machine, running it uses secure-coding profile
./my-agent "analyze this codebase"
# Equivalent to: xor --profile secure-coding "analyze this codebase"
```

The shipped binary still allows `--profile` to select a different profile from disk, but the embedded profile is the default if none is specified.

## Default Profile

Every Xor binary ships with a `default` profile that provides sensible defaults:

```yaml
name: default
description: "Default Xor agent profile"

provider:
  name: anthropic
  model: claude-sonnet-4
  thinking: medium

sandbox:
  mode: none                    # sandbox disabled by default
  defaultImage: "alpine:latest"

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
