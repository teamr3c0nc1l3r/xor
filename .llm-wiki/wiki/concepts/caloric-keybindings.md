---
type: concept
status: draft
created: 2026-05-29
layer: cli
parent: caloric-cli
---

# caloric-cli: Keybindings

**Layer:** [[caloric-cli]] (CLI Layer)
**Source:** [[pi-feature-spec]] §19 — Keybindings

Keyboard shortcuts for terminal UI interactions. Grouped by category.

## Editor

| Action | Default | Priority |
|--------|---------|----------|
| Move cursor left | Left / Ctrl+B | Must-have |
| Move cursor right | Right / Ctrl+F | Must-have |
| Move cursor up | Up | Must-have |
| Move cursor down | Down | Must-have |
| Move word left | Alt+Left / Ctrl+Left | Should-have |
| Move word right | Alt+Right / Ctrl+Right | Should-have |
| Home | Home / Ctrl+A | Must-have |
| End | End / Ctrl+E | Must-have |
| Delete char left | Backspace | Must-have |
| Delete char right | Delete / Ctrl+D | Must-have |
| Delete word left | Ctrl+W | Should-have |
| Delete line | Ctrl+U | Should-have |
| Insert newline | Shift+Enter | Must-have |
| Submit | Enter | Must-have |
| Tab / autocomplete | Tab | Must-have |

## Application

| Action | Default | Priority |
|--------|---------|----------|
| Clear editor | Ctrl+C | Must-have |
| Quit | Ctrl+C twice | Must-have |
| Cancel/abort | Escape | Must-have |
| Open model selector | Ctrl+L | Should-have |
| Cycle model forward | Ctrl+P | Should-have |
| Cycle model backward | Shift+Ctrl+P | Nice-to-have |
| Cycle thinking | Shift+Tab | Should-have |
| Collapse/expand tools | Ctrl+O | Should-have |
| Collapse thinking | Ctrl+T | Should-have |
| External editor | Ctrl+G | Should-have |

## Session

| Action | Default | Priority |
|--------|---------|----------|
| Resume sessions | Ctrl+R | Should-have |
| New session | Ctrl+N | Should-have |

## Tree Navigation

| Action | Default | Priority |
|--------|---------|----------|
| Navigate entries | ↑/↓ | Must-have |
| Page up/down | ←/→ | Should-have |
| Fold/unfold | Ctrl+← / Ctrl+→ | Should-have |
| Set label | Shift+L | Nice-to-have |
| Filter mode | Ctrl+O | Should-have |

## Custom Configuration

```yaml
keybindings:
  tui.input.newLine: "alt+enter"
  tui.input.submit: "ctrl+enter"
  app.tools.expand: "ctrl+shift+o"
```

## References

- [[pi-feature-spec]] §19
- [[caloric-cli-modes]]
- [[caloric-editor]]
