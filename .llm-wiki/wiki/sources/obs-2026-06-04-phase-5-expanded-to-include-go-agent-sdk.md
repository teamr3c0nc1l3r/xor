---
type: source
title: "Observation: Phase 5 expanded to include Go Agent SDK"
slug: obs-2026-06-04-phase-5-expanded-to-include-go-agent-sdk
status: observation
created: 2026-06-04
updated: 2026-06-04
relevance: high
observed_at: 2026-06-04T04:42:23.667Z
tags: ["xor", "phase5", "go-sdk", "architecture"]
source_context: "Updating Go SDK phase page to agent SDK scope"
---
# ⭐ Observation: Phase 5 expanded to include Go Agent SDK
Updated xor-impl-extensions.md concept page: phase renamed to "Capn Proto Extensions + Go Agent SDK". Added xor-sdk/go package surface (NewAgent, Prompt, RegisterTool, OnHook, Session, Close), Stream type for response streaming, ToolDefinition type for tool registration, and a full Go Agent SDK subsection with usage example and comparison table vs xor-extension/sdk. Testable deliverable now covers both the extension SDK path (tool extension in Go) and the agent SDK path (Go program importing xor-sdk/go).
*Relevance: high*

*Context: Updating Go SDK phase page to agent SDK scope*

*Tags: xor phase5 go-sdk architecture*
---
*Observed: 2026-06-04T04:42:23.667Z*