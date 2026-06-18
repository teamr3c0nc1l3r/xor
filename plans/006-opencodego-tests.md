# Plan 006: Add unit tests for xor-llm/opencodego provider

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise.
>
> **Drift check (run first)**: `git diff --stat e0fa079..HEAD -- xor-llm/opencodego/`
> If any source file in the package has changed, compare the file list
> against the live directory before proceeding.

## Status

- **Priority**: P1
- **Effort**: L (one to two focused days)
- **Risk**: LOW (no production code changes)
- **Depends on**: none
- **Category**: tests
- **Planned at**: commit `e0fa079`, 2026-06-16
- **Bead**: `caloric-66l`

## Why this matters

`xor-llm/opencodego/` is the **only** LLM provider wired into the CLI
(`xor-cli/main.go:122-141`). Every agent interaction — every prompt,
every tool-call cycle, every streamed response — flows through it. The
package contains 5 files (893 LOC):

- `provider.go` (~306 lines) — HTTP client, SSE stream reader, model
  listing, auth handling
- `converter.go` (~447 lines) — translates between `xorllm` message
  types and the OpenAI-compatible wire format (the most complex
  mapping in the codebase: nested content blocks, tool-call
  serialization, usage aggregation)
- `models.go` (~127 lines) — model registry/catalog
- `env.go` (~13 lines) — `GetAPIKey()` env var lookup
- (one more file — `errors.go` or `client.go` — check the directory)

**Zero `_test.go` files exist.** The converter alone handles
non-trivial data shape transformations (Message → chatRequest →
chatResponse → Response, including tool-use blocks, thinking blocks,
multi-modal content). A regression in this code silently breaks
agent behavior with no test net.

This is the highest-leverage test gap in the codebase because every
user-facing feature ultimately depends on this provider.

## Current state

`xor-llm/opencodego/` directory (verify with `ls xor-llm/opencodego/`):

| File           | Purpose                                              | ~LOC |
|----------------|------------------------------------------------------|------|
| `provider.go`  | HTTP client, SSE parsing, model listing, auth        | 306  |
| `converter.go` | `xorllm` types ↔ OpenAI wire format                  | 447  |
| `models.go`    | Built-in model catalog                               | 127  |
| `env.go`       | `GetAPIKey()` reads `OPENCODE_GO_API_KEY`            | 13   |

The exported constructor is `opencodego.New(name string, cfg xorllm.ProviderConfig, opts ...Option) Provider`.

The `xorllm.Provider` interface (in `xor-llm/provider.go`) is:

```go
type Provider interface {
    Name() string
    Models(ctx context.Context) ([]Model, error)
    Chat(ctx context.Context, req Request) (*Response, error)
    Stream(ctx context.Context, req Request) (<-chan Event, error)
}
```

`provider.go` likely has an internal `httpClient *http.Client` field
(or constructs one per call) that the test must intercept. The
canonical approach is to inject a `*http.Client` via a constructor
option (`WithHTTPClient`) — check if that already exists; if not, this
plan will add it (minimal, additive change).

## Commands you will need

| Purpose   | Command                                                | Expected on success |
|-----------|--------------------------------------------------------|---------------------|
| Build     | `cd xor && go build ./...`                             | exit 0               |
| Test new  | `cd xor && go test ./xor-llm/opencodego/ -v`          | all pass             |
| Test all  | `cd xor && go test ./...`                              | all pass             |
| Coverage  | `cd xor && go test ./xor-llm/opencodego/ -cover`      | ≥ 70% statement coverage |

## Scope

**In scope** (create all of these):

- `xor-llm/opencodego/converter_test.go` — round-trip tests
- `xor-llm/opencodego/provider_test.go` — HTTP + streaming tests
  (may already exist with that name; check first and extend if so)
- `xor-llm/opencodego/models_test.go` — model catalog
- `xor-llm/opencodego/env_test.go` — env var lookup

**Optionally in scope** (small, additive):

- `xor-llm/opencodego/provider.go` — add a `WithHTTPClient(*http.Client)`
  option if not present. This is the *only* allowed production change
  in this plan, and only if needed for testability

**Out of scope**:

- Replacing the SSE parsing with a third-party SSE library
- Changes to `xorllm` types (Message, Request, Response, Event) in
  `xor-llm/types.go`
- A live integration test against the real OpenCode Go API (network
  dependency; out of scope for unit tests)
- Reorganizing the package (splitting converter.go into smaller files)
- A benchmark suite (defer; not in the audit's findings)

## Git workflow

- Branch: `test/opencodego-provider`
- Two commits if `WithHTTPClient` is added (one for the option, one for
  the tests); otherwise one commit
- Commit messages: `test(opencodego): add unit tests for converter, provider, models, env`
- Do NOT push or open a PR

## Steps

### Step 1: Check for existing WithHTTPClient option

Run `grep -n 'WithHTTPClient\|httpClient' xor-llm/opencodego/provider.go`.

- If a `WithHTTPClient` option exists: skip to Step 3
- If not: add a minimal one (Step 2)

**Verify**: grep output recorded; the absence/presence of `WithHTTPClient` is known

### Step 2 (only if needed): add WithHTTPClient option

In `xor-llm/opencodego/provider.go`, add:

```go
// WithHTTPClient overrides the default *http.Client. Used primarily for
// testing; the default is http.DefaultClient with a 30s timeout.
func WithHTTPClient(c *http.Client) Option {
    return func(p *provider) {
        if c != nil {
            p.httpClient = c
        }
    }
}
```

This requires a `provider` struct (not the interface) to have an
`httpClient` field. If the struct field doesn't exist, add it (along
with a `var defaultHTTPClient = &http.Client{Timeout: 30 * time.Second}`
default). This is the ONLY production change allowed in this plan.

**Verify**: `cd xor && go build ./...` → exit 0

### Step 3: Converter round-trip tests

Create `xor-llm/opencodego/converter_test.go`. Use table-driven tests
for each direction:

```go
func TestConverterRequestRoundTrip(t *testing.T) {
    cases := []struct {
        name string
        in   xorllm.Request
    }{
        {"simple-text", xorllm.Request{
            Model: "deepseek-v4-flash",
            Messages: []xorllm.Message{
                {Role: xorllm.RoleUser, Content: []xorllm.ContentBlock{
                    {Type: xorllm.ContentText, Text: "hello"},
                }},
            },
        }},
        {"with-system-prompt", xorllm.Request{
            Model: "kimi-k2.6",
            SystemPrompt: "you are a coding agent",
            Messages: []xorllm.Message{ /* user */ },
        }},
        {"with-tool-use-and-result", xorllm.Request{
            Model: "kimi-k2.6",
            Tools: []xorllm.ToolDefinition{ /* read tool */ },
            Messages: []xorllm.Message{
                {Role: xorllm.RoleAssistant, Content: []xorllm.ContentBlock{
                    {Type: xorllm.ContentToolUse, ToolUseID: "tc-1", ToolName: "read", Input: `{"path":"/etc/hostname"}`},
                }},
                {Role: xorllm.RoleUser, Content: []xorllm.ContentBlock{
                    {Type: xorllm.ContentToolResult, ToolUseID: "tc-1", Content: "myhost"},
                }},
            },
        }},
        {"with-thinking-blocks", xorllm.Request{
            Model: "deepseek-v4-pro",
            Messages: []xorllm.Message{
                {Role: xorllm.RoleAssistant, Content: []xorllm.ContentBlock{
                    {Type: xorllm.ContentThinking, Thinking: "let me think..."},
                    {Type: xorllm.ContentText, Text: "answer"},
                }},
            },
        }},
    }
    for _, tc := range cases {
        t.Run(tc.name, func(t *testing.T) {
            wire := toWireRequest(tc.in)
            back := fromWireRequest(wire) // or similar — adapt to actual API
            if !requestsEqual(tc.in, back) {
                t.Errorf("round trip mismatch:\nin:  %+v\nback: %+v", tc.in, back)
            }
        })
    }
}
```

Test the response direction similarly: a sample `chatResponse` JSON
should decode into a `xorllm.Response` with the right content blocks,
usage, and tool calls.

**Verify**: `cd xor && go test ./xor-llm/opencodego/ -run TestConverter -v` → PASS

### Step 4: Provider HTTP tests (non-streaming)

Create or extend `xor-llm/opencodego/provider_test.go`. Use
`httptest.NewServer` to mock the OpenCode Go API:

```go
func TestProviderChatSuccess(t *testing.T) {
    var receivedReq chatRequest
    server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        json.NewDecoder(r.Body).Decode(&receivedReq)
        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode(chatResponse{
            ID: "chatcmpl-1",
            Choices: []chatChoice{{
                Index: 0,
                Message: chatMessage{
                    Role: "assistant",
                    Content: "hi back",
                },
            }},
            Usage: chatUsage{TotalTokens: 5},
        })
    }))
    defer server.Close()

    p := opencodego.New("test", xorllm.ProviderConfig{APIKey: "test-key"},
        opencodego.WithBaseURL(server.URL),
        opencodego.WithHTTPClient(server.Client()))

    resp, err := p.Chat(context.Background(), xorllm.Request{
        Model: "deepseek-v4-flash",
        Messages: []xorllm.Message{{Role: xorllm.RoleUser, Content: []xorllm.ContentBlock{
            {Type: xorllm.ContentText, Text: "hi"},
        }}},
    })
    if err != nil { t.Fatal(err) }
    if resp.Text() != "hi back" { t.Errorf("got %q", resp.Text()) }
    if receivedReq.Model != "deepseek-v4-flash" { t.Errorf("model not forwarded: %q", receivedReq.Model) }
    if receivedReq.Messages[0].Content != "hi" { t.Errorf("message not forwarded") }
}
```

Test cases:

1. Successful chat → response decoded correctly
2. HTTP 401 with API error body → `Chat` returns wrapped error
3. HTTP 429 (rate limit) → wrapped error mentioning "rate limit"
4. HTTP 500 → wrapped error
5. Missing API key → constructor returns nil OR first call returns error
   (match current behavior)
6. Request body contains the right model and messages

**Verify**: `cd xor && go test ./xor-llm/opencodego/ -run TestProvider -v` → PASS

### Step 5: Provider SSE streaming tests

The `Stream` method returns `<-chan Event`. Test the streaming path:

```go
func TestProviderStreamSuccess(t *testing.T) {
    server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "text/event-stream")
        flusher, _ := w.(http.Flusher)
        events := []string{
            `data: {"id":"chatcmpl-1","choices":[{"delta":{"content":"hello "}}]}`,
            `data: {"id":"chatcmpl-1","choices":[{"delta":{"content":"world"}}]}`,
            `data: {"id":"chatcmpl-1","choices":[{"delta":{},"finish_reason":"stop"}],"usage":{"total_tokens":2}}`,
            `data: [DONE]`,
        }
        for _, e := range events {
            fmt.Fprintln(w, e)
            flusher.Flush()
        }
    }))
    defer server.Close()

    p := opencodego.New("test", xorllm.ProviderConfig{APIKey: "test-key"},
        opencodego.WithBaseURL(server.URL),
        opencodego.WithHTTPClient(server.Client()))

    events, err := p.Stream(context.Background(), xorllm.Request{Model: "deepseek-v4-flash"})
    if err != nil { t.Fatal(err) }

    var got []string
    for ev := range events {
        if ev.Type == "delta" && ev.Delta != nil {
            got = append(got, ev.Delta.Text)
        }
    }
    if strings.Join(got, "") != "hello world" {
        t.Errorf("streamed text mismatch: %q", strings.Join(got, ""))
    }
}
```

Test cases:

1. Successful stream → events in order, text concatenated correctly
2. Stream with error event → emits `Event{Type: "error"}` and closes
3. Stream with `[DONE]` sentinel → emits final `done` event and closes
4. Stream with HTTP error before any data → emits `error` event
5. Stream interrupted by `context.Cancel` → channel closes cleanly
6. Malformed SSE line → handled gracefully (skipped or error event)

**Verify**: `cd xor && go test ./xor-llm/opencodego/ -run TestStream -v` → PASS

### Step 6: Models and env tests

`models_test.go`:

- `TestModelsCatalog`: assert the built-in catalog returns the expected
  list (or a minimum count with specific model IDs present)

`env_test.go`:

- `TestGetAPIKey`: set `OPENCODE_GO_API_KEY` via `t.Setenv`; assert
  `GetAPIKey()` returns it
- Empty env → returns empty string (no panic)

**Verify**: `cd xor && go test ./xor-llm/opencodego/ -run 'TestModels|TestGetAPIKey' -v` → PASS

### Step 7: Run full test suite with coverage

**Verify**: `cd xor && go test -cover ./xor-llm/opencodego/` → all pass, coverage ≥ 70%

**Verify**: `cd xor && go test ./...` → all pass, no regressions

### Step 8: Commit

If `WithHTTPClient` was added: stage `provider.go` in commit 1, then
the new test files in commit 2.
If not: one commit with all new test files.

**Verify**: `git log --oneline -3` shows the expected commits

## Test plan

- `converter_test.go` — round-trip tests (Request, Response, Event)
- `provider_test.go` — HTTP non-streaming (success, errors, missing key)
- `provider_test.go` (extended) — SSE streaming (success, error event,
  cancel, malformed line)
- `models_test.go` — catalog sanity
- `env_test.go` — env var lookup
- All use `httptest.NewServer` for HTTP; no real network
- All use `t.Setenv` and `t.Cleanup` to avoid env pollution

## Done criteria

- [ ] `cd xor && go build ./...` exits 0
- [ ] `cd xor && go vet ./...` exits 0
- [ ] `cd xor && go test ./xor-llm/opencodego/` exits 0
- [ ] `cd xor && go test ./...` exits 0 (no regressions elsewhere)
- [ ] Coverage ≥ 70% for the package
- [ ] `ls xor-llm/opencodego/*_test.go | wc -l` returns ≥ 3
- [ ] No production source files modified (unless `WithHTTPClient` was
  added; that single addition is allowed)
- [ ] Bead `caloric-66l` closed at session end

## STOP conditions

- The `Provider` interface or `xorllm` types change is needed to make
  the code testable. STOP — that's a larger refactor.
- The `httptest.NewServer` approach can't intercept the requests because
  the provider hardcodes a global `http.Client` and ignores the
  `BaseURL` config field. STOP and propose adding a `WithHTTPClient`
  option as a precondition (separate plan).
- The SSE stream parser is so tangled with the response parser that
  separating them for testing requires a non-trivial refactor. STOP and
  propose a smaller-scoped test plan.
- The provider depends on package-level globals that prevent isolated
  testing. STOP and report — this signals a wider design issue.

## Maintenance notes

- `httptest.NewServer` + `WithHTTPClient(server.Client())` is the
  standard pattern; future provider tests should follow it
- The `WithHTTPClient` option (if added) is in the public API; a future
  `Retry-After` or custom transport middleware could use the same hook
- A live integration test against the real OpenCode Go API is *not* in
  this plan. If/when one is added, gate it behind a build tag
  (`//go:build integration`) so it doesn't run on every `go test`
- The Kimi K2.7 schema-incompatibility issue (see
  `obs-2026-06-16-kimi-schema-incompatibility` if you create that
  observation) is **not** a converter bug; it's a provider-side issue
  between the OpenCode Go gateway and Moonshot's validator. A test
  asserting the converter emits standard OpenAI schemas is sufficient.
