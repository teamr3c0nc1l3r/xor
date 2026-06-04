---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# Snowball Phase 13: Message Queue & Auto-Retry

**Layer:** [[xor-agent]] (Agent Framework)
**Methodology:** Snowball — this phase ends with a testable deliverable.

## Goal

Steering messages (Enter during streaming), follow-up messages (Alt+Enter), exponential backoff retry for transient errors, retry events.

## Testable Deliverable

Enter during streaming queues steering message. Alt+Enter queues follow-up. API 429 triggers retry with backoff. Escape cancels retry.

## Dependencies

Previous snowball phases must be complete before this phase starts.

## Packages

```
xor-cli/: message_queue.go, retry.go
```

## Key Interfaces & Types

```go
MessageQueue { Enqueue(msg, mode), Dequeue() -> Msg, Pending() -> int }. MessageMode { Steering, FollowUp, Immediate }. Retrier { Do(ctx, fn) -> Result, OnRetry -> Event }
```

## Test Plan

go test with mock provider returning 429. Manual: Enter during streaming sees steering queued.

## References

- [[xor-agent-loop]]
- [[xor-tool-system]]
- [[xor-session-management]]
- [[*xor-* specs from concept pages]]
