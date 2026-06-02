---
type: concept
status: draft
created: 2026-05-29
layer: cli
parent: caloric-cli
---

# caloric-cli: Auto-Retry

**Layer:** [[caloric-cli]] (CLI Layer)
**Source:** [[pi-feature-spec]] §17 — Auto-Retry

Automatic retry on transient LLM API errors: overloaded, rate limited, 5xx.

## Config

```yaml
retry:
  enabled: true
  maxAttempts: 3
  baseDelayMs: 1000    # Exponential backoff starting point
  maxDelayMs: 30000    # Cap on delay
```

## Retry Logic

```
Error → check transient → yes → delay → retry → success → done
                                ↓                     fail
                             retry again       max attempts → report error
```

Transient errors:
- HTTP 529 (overloaded)
- HTTP 429 (rate limited)
- HTTP 5xx (server error)
- Connection errors

## Events

```go
type RetryEvent struct {
    Attempt     int
    MaxAttempts int
    DelayMs     int
    ErrorMsg    string
}

type RetryResult struct {
    Success bool
    Attempt int
    Error   string // final error if failed
}
```

## Abort

In-flight retries can be aborted (Escape key, RPC abort command).

## References

- [[pi-feature-spec]] §17
- [[caloric-llm-provider-system]]
- [[caloric-message-queue]]
