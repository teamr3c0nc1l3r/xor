---
type: source
title: "Observation: Multi-provider features: --list-models, TUI model cycling, provider config"
slug: obs-2026-06-07-multi-provider-features-list-models-tui-model-cycling-provid
status: observation
created: 2026-06-07
updated: 2026-06-07
relevance: high
observed_at: 2026-06-07T18:07:00.254Z
tags: ["providers", "models", "tui", "cycling"]
source_context: "Implementing multi-provider features for xor-cli"
---
# ⭐ Observation: Multi-provider features: --list-models, TUI model cycling, provider config
Implemented three multi-provider features for xor-cli:

1. **models_cmd.go** — New file with HandleListModels() that calls provider.Models(ctx), supports --provider filter, and formats output as a dynamic-width table (ID | Provider | Context | Tools | Thinking). Activated via --list-models flag.

2. **TUI model cycling** — Added models list and modelIdx to Model struct. Ctrl+P cycles through available models, updating both the agent (via new Agent.SetModel()) and the footer display. Welcome screen updated to mention Ctrl+P. RunOptions.Models passes the model list.

3. **Provider config** — Already supported multiple providers via the providers map in config.yaml. The --provider flag and config provider field already handled selection. No changes needed to config_loader.go.

Files changed:
- xor-cli/models_cmd.go (new)
- xor-cli/main.go (--list-models handler, model fetch for TUI)
- xor-cli/flags.go (--list-models flag)
- xor-agent/agent.go (SetModel/Model methods)
- xor-cli/tui/model.go (models list, modelIdx, cycleModel method)
- xor-cli/tui/update.go (Ctrl+P key binding)
- xor-cli/tui/view.go (welcome screen hint)
- xor-cli/tui/app.go (Models in RunOptions, pass to NewModel)

All tests pass.
*Relevance: high*

*Context: Implementing multi-provider features for xor-cli*

*Tags: providers models tui cycling*
---
*Observed: 2026-06-07T18:07:00.254Z*