---
type: concept
status: draft
created: 2026-05-29
layer: llm
parent: caloric-llm
---

# caloric-llm: Thinking / Reasoning

**Layer:** [[caloric-llm]] (LLM Library)
**Source:** [[pi-feature-spec]] §6 — Thinking/Reasoning

Extended thinking support, also known as reasoning — the model's internal chain-of-thought before producing visible output.

## Levels

Caloric supports 6 levels, matching Pi's convention:

| Level | Value | Display |
|-------|-------|---------|
| off | 0 | No thinking |
| minimal | 1 | Very brief |
| low | 2 | Short |
| medium | 3 | Default |
| high | 4 | Long |
| xhigh | 5 | Maximum (OpenAI codex-max) |

## Per-Provider Mapping

Each provider expresses thinking differently:

- **Anthropic**: `thinking.type: "enabled"` + `thinking.budget_tokens`
- **OpenAI**: `reasoning_effort: "low" | "medium" | "high"`
- **Google**: `thinking_config.thinking_budget`

Each provider implementation maps Caloric levels to the provider's native format. Models declare support via the `Reasoning` flag.

## In Agent Loop

- The thinking level is set per-request via `Request.Thinking`
- Thinking content blocks are rendered separately from text
- Thinking level can be changed mid-session (stored in session entries)
- Editor border color reflects current level (via theme tokens)

## Config

```yaml
thinking:
  defaultLevel: medium
  budgets:                # provider-specific token budgets
    anthropic:
      low: 4096
      medium: 8192
      high: 16384
```

## References

- [[pi-feature-spec]] §6
- [[caloric-llm-model-system]]
