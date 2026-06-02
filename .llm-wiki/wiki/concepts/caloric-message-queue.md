---
type: concept
status: draft
created: 2026-05-29
layer: cli
parent: caloric-cli
---

# caloric-cli: Message Queue

**Layer:** [[caloric-cli]] (CLI Layer)
**Source:** [[pi-feature-spec]] §14 — Message Queue

Users can submit messages while the agent is working. The queue manages delivery timing.

## Message Types

| Type | When Delivered | Trigger |
|------|----------------|---------|
| Steering | After current tool batch completes | Enter (while streaming) |
| Follow-up | After agent finishes all work | Alt+Enter (while streaming) |
| Immediate | Immediately | Not streaming |

## Queue States

```go
type MessageQueue struct {
    steering  []string    // Queued steering messages
    followUp  []string    // Queued follow-up messages
    mode      QueueMode   // "one-at-a-time" or "all"
}
```

## Delivery Modes

| Mode | Behavior |
|------|----------|
| `one-at-a-time` (default) | One message per assistant turn |
| `all` | Deliver all queued at once |

## Abort / Retrieve

- **Escape**: Aborts streaming, restores queued messages to editor
- **Alt+Up**: Pulls queued messages back to editor for editing

## Extension API

```go
// Send steering message
session.SendSteer(ctx, "Focus on error handling")

// Send follow-up
session.SendFollowUp(ctx, "Then summarize")
```

## RPC Equivalents

In RPC mode:
```json
{"type":"steer", "message":"Stop and do this instead"}
{"type":"follow_up", "message":"After you're done, also do this"}
```

## References

- [[pi-feature-spec]] §14
- [[caloric-cli-modes]]
- [[caloric-agent-loop]]
