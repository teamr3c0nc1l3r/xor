---
type: source
title: "Observation: TUI error handling hardened: no more stuck ModeStreaming"
slug: obs-2026-06-08-tui-error-handling-hardened-no-more-stuck-modestreaming
status: observation
created: 2026-06-08
updated: 2026-06-08
relevance: high
observed_at: 2026-06-08T21:30:59.150Z
tags: ["xor", "tui", "error-handling", "streaming"]
---
# ⭐ Observation: TUI error handling hardened: no more stuck ModeStreaming
Fixed the xor TUI hanging in 'ModeStreaming' after API errors (e.g., 401 Missing API key). Three-layer fix:

1. bridge.go: recover() guard in RunPrompt sends error StreamMsg on panic instead of silently closing the channel.
2. model.go: waitForStream never returns nil (Bubble Tea v1.1.0 silently drops nil from commands). Returns error StreamMsg when channel closes without a message.
3. update.go: handleStreamError transitions to ModeInput (not ModeError), calls StopStreaming(), nils streamEvents, closes abortChan. Editor is immediately usable again after error.

Files: xor/xor-cli/tui/{bridge.go,model.go,update.go}
Branch: impl/phase-0-core-types
*Relevance: high*

*Tags: xor tui error-handling streaming*
---
*Observed: 2026-06-08T21:30:59.150Z*