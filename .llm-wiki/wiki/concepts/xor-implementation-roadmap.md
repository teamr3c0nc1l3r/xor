---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# xor: Implementation Roadmap

**Methodology:** Snowball — each phase produces a testable deliverable that builds on the previous.

## Phase Overview

| Phase | Name | Testable Deliverable | Dependencies | Duration |
|-------|------|---------------------|--------------|----------|
| 0 | Core Types & Provider | xor-llm unit tests pass with MockProvider | None | 1-2 weeks |
| 1 | Minimal Agent + Print Mode | xor -p "hello" works | Phase 0 | 1-2 weeks |
| 2 | All Built-in Tools | All 7 tools work from print mode | Phase 1 | 1-2 weeks |
| 3 | Session Storage (Turso) | Session resume preserves messages | Phase 1, Turso SDK | 1 week |
| 4 | Compaction & Context | Auto-compaction triggers on full context | Phase 3 | 1 week |
| 5 | Capn Proto Extensions + Go Agent SDK | Load custom tool extension | Phase 2, Capn Proto | 2 weeks |
| 6 | Sandbox Provider | Sandboxed tools run through local provider | Phase 2 | 1 week |
| 7 | Config & Profiles | --profile loads correct merged config | Phase 1 | 1 week |
| 8 | Skills, Prompts & Context | Skill injection in system prompt | Phase 1 | 1 week |
| 9 | Bubble Tea Interactive TUI | xor launches interactive TUI | Phase 1, Phase 3, Bubble Tea | 2-3 weeks |
| 10 | TUI Editor & Output Polish | @ completion, diffs, themes | Phase 9 | 1-2 weeks |
| 11 | Additional LLM Providers | --provider openai works | Phase 0 | 1 week |
| 12 | Ship Pipeline | xor ship produces standalone binary | After Phase 14 completes | 1 week |
| 13 | Message Queue & Retry | Steering/follow-up + retry on 429 | Phase 1 | 1 week |
| 14 | TypeScript Agent SDK | TS program spawns XOR, sends prompt, streams response | Phase 5 (Capnp), Phase 1 | 2 weeks |

## Snowball Visual

```mermaid
graph TD
    P0[Phase 0: Core Types] --> P1[Phase 1: Agent + Print]
    P1 --> P2[Phase 2: All Tools]
    P1 --> P3[Phase 3: Turso Sessions]
    P3 --> P4[Phase 4: Compaction]
    P2 --> P5[Phase 5: Capn Proto Extensions + Go SDK]
    P2 --> P6[Phase 6: Sandbox]
    P1 --> P7[Phase 7: Config + Profiles]
    P1 --> P8[Phase 8: Skills + Prompts]
    P1 --> P13[Phase 13: Message Queue + Retry]
    P0 --> P11[Phase 11: More Providers]
    P9[Phase 9: Bubble Tea TUI] --> P10[Phase 10: TUI Polish]
    P1 --> P9
    P3 --> P9
    P14 --> P12[Phase 12: Ship Pipeline]
    P5 --> P14[Phase 14: TypeScript SDK]
```

## Dependency Tree

- **Phase 0** → 1, 11
- **Phase 1** → 2, 3, 7, 8, 9, 13
- **Phase 2** → 5, 6
- **Phase 5** → 14
- **Phase 3** → 4, 9
- **Phase 14** → 12
- **Phase 9** → 10

> **Note:** Phase 12 (Ship Pipeline) is post-MVP. It requires a working agent first, and the TypeScript SDK before packaging.

## Technology Stack

| Component | Technology | Pure Go? |
|-----------|-----------|----------|
| LLM Provider protocol | `net/http` (stdlib) | ✅ |
| Session storage | Turso (`turso.tech/database/tursogo`) | ✅ (purego FFI) |
| Extension RPC | Capn Proto (`capnproto.org/go/capnp/v3`) | ✅ |
| TypeScript SDK | npm package (@xor/sdk) with capnp-ts | ✅ Pure JS |
| Go Agent SDK | xor-sdk/go (Go module) | ✅ Pure Go |
| TUI | Bubble Tea (`charmbracelet/bubbletea`) | ✅ |
| Markdown rendering | Glamour (`charmbracelet/glamour`) | ✅ |
| Diffing | gotextdiff (`hexops/gotextdiff`) | ✅ |
| File watching | fsnotify (`fsnotify/fsnotify`) | ✅ |
| Config | `gopkg.in/yaml.v3` | ✅ |
| Styling | Lip Gloss (`charmbracelet/lipgloss`) | ✅ |
| TUI widgets | Bubbles (`charmbracelet/bubbles`) | ✅ |
| Async groups | `golang.org/x/sync/errgroup` | ✅ |

## References

Implementation phase specs:
- [[xor-impl-foundation]]
- [[xor-impl-agent-print]]
- [[xor-impl-all-tools]]
- [[xor-impl-session]]
- [[xor-impl-compaction]]
- [[xor-impl-extensions]]
- [[xor-impl-sandbox]]
- [[xor-impl-config-profiles]]
- [[xor-impl-skills]]
- [[xor-impl-tui-basics]]
- [[xor-impl-tui-polish]]
- [[xor-impl-providers]]
- [[xor-impl-ship]]
- [[xor-impl-message-queue]]
- [[xor-impl-sdk-ts]]

Architecture reference:
- [[xor-agent]]
- [[xor-cli]]
- [[xor-llm]]
- [[xor-extension-system]]
- [[xor-plugin-sandbox-provider]]
