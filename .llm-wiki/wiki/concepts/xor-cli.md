---
type: concept
status: draft
layer: cli
parent: xor
---

# xor-cli

**Layer:** CLI Layer — the top layer of xor's [[three-layer-architecture]].

xor-cli provides the terminal interface and user-facing commands, including operation modes, input editor, output display, configuration, profile system, and the ship build pipeline.

## Subsystems

| Subsystem | Description | Priority | Status |
|-----------|-------------|----------|--------|
| [[xor-cli-modes]] | Interactive, print, JSON, RPC, SDK modes | Must-have | Spec |
| [[xor-cli-interface]] | Flag system, file args, pipe, env vars | Must-have | Spec |
| [[xor-editor]] | Input editor with @-completion, multi-line, external | Must-have | Spec |
| [[xor-output-display]] | Markdown rendering, tool boxes, footer, status | Must-have | Spec |
| [[xor-configuration]] | 4-layer YAML config (default/global/project/CLI) | Must-have | Spec |
| [[xor-profiles]] | Named inheritable YAML profiles, deep-merge | Must-have | Spec |
| [[xor-ship-system]] | Build pipeline: compile + embed + single binary | Should-have | Spec |
| [[xor-theme-system]] | 51 color tokens, JSON format, auto hot-reload | Should-have | Spec |
| [[xor-keybindings]] | 6 categories, YAML customization, priority-tagged | Should-have | Spec |
| [[xor-message-queue]] | Steering + follow-up message delivery | Should-have | Spec |
| [[xor-auto-retry]] | Exponential backoff, configurable attempts | Must-have | Spec |

## References

- [[xor]] — Project entity
- [[xor-agent]] — Agent framework layer
- [[xor-llm]] — LLM library layer
- [[pi-feature-spec]] — Pi feature audit
