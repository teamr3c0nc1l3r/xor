---
type: concept
status: draft
created: 2026-05-29
layer: cli
parent: caloric-cli
---

# caloric-cli: Theme System

**Layer:** [[caloric-cli]] (CLI Layer)
**Source:** [[pi-feature-spec]] §11 — Theme System

JSON theme files defining all terminal UI colors.

## Format

```json
{
  "name": "my-theme",
  "vars": {
    "blue": "#0066cc"
  },
  "colors": {
    "accent": "blue",
    "text": "",
    "muted": 242,
    ...
  }
}
```

## Color Tokens (51 required)

| Category | Count | Examples |
|----------|-------|---------|
| Core UI | 11 | accent, border, success, error, warning, muted, dim, text, thinkingText, borderAccent, borderMuted |
| Backgrounds | 11 | selectedBg, userMessageBg, toolPendingBg, toolSuccessBg, toolErrorBg, toolTitle, toolOutput, customMessageBg/Text/Label |
| Markdown | 10 | mdHeading, mdLink, mdCode, mdCodeBlock, mdQuote, mdHr, mdListBullet |
| Diffs | 3 | toolDiffAdded, toolDiffRemoved, toolDiffContext |
| Syntax | 9 | syntaxComment, syntaxKeyword, syntaxFunction, syntaxVariable, syntaxString, syntaxNumber, syntaxType, syntaxOperator, syntaxPunctuation |
| Thinking | 6 | thinkingOff→Xhigh (editor border per level) |
| Bash | 1 | bashMode |

## Color Values

| Format | Example | Notes |
|--------|---------|-------|
| Hex | `"#ff0000"` | 24-bit RGB |
| 256-color | `39` | xterm palette index |
| Variable | `"blue"` | References `vars` |
| Default | `""` | Terminal default |

## Hot Reload

When the active theme file is modified, Caloric reloads it automatically.

## Discovery

| Scope | Path |
|-------|------|
| Built-in | dark, light |
| Global | `~/.caloric/themes/*.json` |
| Project | `.caloric/themes/*.json` |

## Theme API

```go
type Theme struct {
    Name   string
    Colors map[string]string  // resolved color values
    Vars   map[string]string
}

func (t *Theme) Fg(color, text string) string   // foreground
func (t *Theme) Bg(color, text string) string   // background
func (t *Theme) Bold(text string) string
func (t *Theme) Dim(text string) string
```

## References

- [[pi-feature-spec]] §11
- [[caloric-output-display]]
