---
type: concept
status: draft
created: 2026-05-29
layer: cli
parent: caloric-cli
---

# caloric-cli: Output Display

**Layer:** [[caloric-cli]] (CLI Layer)
**Source:** [[pi-feature-spec]] §16 — Output Display

Rendering conversation output in the terminal.

## Renderers

| Content | Rendering | Priority |
|---------|-----------|----------|
| Markdown | Headers, bold, italic, code, links, lists, quotes, HRs | Must-have |
| Code blocks | Syntax-highlighted with language detection | Must-have |
| Thinking blocks | Muted/dimmed text, separate styling | Should-have |
| Tool output | Collapsible boxes, color-coded by status | Should-have |
| Diffs | Green for added, red for removed, gray for context | Should-have |
| Images | Kitty/iTerm2/Ghostty protocol | Nice-to-have |
| Custom messages | Extension-defined renderers | Nice-to-have |

## Footer

Shown in interactive mode at the bottom of the terminal:

```
/home/k/project  │  my-session  │  claude-sonnet-4  │  12.5k tokens  │  $0.03  │  45%
```

- Working directory
- Session name
- Model name
- Token usage (context / cost)
- Thinking level indicator

## Widgets

Persistent content above or below the editor:
- Status indicators (extension status)
- Mode indicators (plan mode, review mode)
- Custom tool state

## Tool Output Boxes

Each tool execution renders as a box with:
- Header: tool name + key arguments
- Body: output content
- Color: pending (dim), success (green), error (red)
- Collapsible with keyboard shortcut

## References

- [[pi-feature-spec]] §16
- [[caloric-cli-modes]]
- [[caloric-theme-system]]
