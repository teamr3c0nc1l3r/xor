---
type: source
id: caloric-5iw
---

# Issue caloric-5iw: Extension event hooks — 15+ lifecycle events

- **ID:** caloric-5iw
- **Type:** feature
- **Priority:** P2
- **Status:** open
- **Owner:** r3c0nc1l3r@proton.me
- **Created:** 2026-06-06

## Description

Hook extension type for lifecycle events: session_start/shutdown, agent_start/end, turn_start/end, before_tool_call, before_provider_request, after_provider_response, model_select, input, user_bash, session_before_fork/compact/tree.

The hook system exists in the extension spec but is not wired to the agent loop. Source: Pi Feature Spec §8.
