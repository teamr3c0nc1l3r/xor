---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# Snowball Phase 9: Bubble Tea Interactive Mode

**Layer:** [[xor-agent]] (Agent Framework)
**Methodology:** Snowball — this phase ends with a testable deliverable.

## Goal

Interactive TUI with Bubble Tea: message editor at bottom, output scroll area, thinking indicator, slash commands, streaming response rendering, model/thinking cycling.

## Testable Deliverable

`xor` launches interactive TUI. User types message, sees streaming response, tools execute with output boxes. /resume and /new work. Model cycling with Ctrl+P.

## Dependencies

Previous snowball phases must be complete before this phase starts.

## Packages

```
xor-cli/tui/: app.go, model.go, msg.go, constants.go, agent_cmd.go, agent_bridge.go. tui/editor/, tui/view/, tui/messages/, tui/commands/, tui/overlay/
```

## Key Interfaces & Types

```go
Model (tea.Model with Msg types). AgentBridge { SendPrompt(msg), StreamResponse() -> chan ResponseEvent, Cancel() }. View components: Editor, OutputView, Footer, ThinkingIndicator, ToolBoxes.
```

## Test Plan

go test ./xor-cli/tui/... with mock agent bridge. Manual: run xor, type a message, see streaming response, use /resume.

## References

- [[xor-agent-loop]]
- [[xor-tool-system]]
- [[xor-session-management]]
- [[*xor-* specs from concept pages]]
