# Plan 005: Add unit tests for xor-agent/tools package

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise.
>
> **Drift check (run first)**: `git diff --stat e0fa079..HEAD -- xor-agent/tools/`
> If any tool source file has changed, compare the "Current state" file
> list against the live directory before proceeding.

## Status

- **Priority**: P1
- **Effort**: M (one focused day; 7 new test files)
- **Risk**: LOW (no production code changes)
- **Depends on**: none (but Plan 004 introduces a `BashPolicy` — coordinate so this plan tests the current `BashTool()` signature; if Plan 004 lands first, adjust `bash_test.go` to use `WithBashPolicy`)
- **Category**: tests
- **Planned at**: commit `e0fa079`, 2026-06-16
- **Bead**: `caloric-mf4`

## Why this matters

`xor-agent/tools/` contains 11 files (872 LOC) implementing every tool the
agent invokes: `bash`, `read`, `write`, `edit`, `grep`, `find`, `ls`, plus
the `MutationQueue` concurrency primitive, the `Registry`, the `Truncate`
helper, and shared types. **Zero `_test.go` files exist.**

These tools are the boundary between the LLM and the user's filesystem,
process tree, and network. A regression in argument parsing, truncation
boundaries, or concurrent file locking silently corrupts results in
production — and there is no safety net to catch it.

This plan adds table-driven tests for each tool and a focused
`MutationQueue` concurrency test, modeled after Go's `testing` package
conventions and following the small-file convention used elsewhere in the
project (e.g., `xor-agent/skills/loader_test.go`).

## Current state

`xor-agent/tools/` directory contents (verify with `ls xor-agent/tools/`):

| File          | Purpose                                                  | Lines |
|---------------|----------------------------------------------------------|-------|
| `bash.go`     | `BashTool()` — runs shell commands via `bash -c`         | ~150  |
| `read.go`     | `ReadTool()` — reads files                               | ~50   |
| `write.go`    | `WriteTool()` — writes/creates files                     | ~80   |
| `edit.go`     | `EditTool()` — string-replace edit                       | ~70   |
| `grep.go`     | `GrepTool()` — regex grep                                | ~120  |
| `find.go`     | `FindTool()` — file/dir name search                      | ~80   |
| `ls.go`       | `LsTool()` — directory listing                           | ~50   |
| `mutation_queue.go` | `MutationQueue` concurrency primitive               | ~120  |
| `registry.go` | `ToolRegistry` lookup/registration                       | ~60   |
| `truncation.go` | `Truncate` helper (50KB / 2000 lines)                  | ~30   |
| `types.go`    | `ToolDefinition`, `ToolResult`, `ToolUpdateEvent`        | ~70   |

`xor-agent/tools/types.go` defines the contract:

```go
type ToolDefinition struct {
    Name        string
    Description string
    Parameters  json.RawMessage
    Execute     func(ctx context.Context, args map[string]any) (*ToolResult, error)
    OnUpdate    func(event ToolUpdateEvent)
}

type ToolResult struct {
    Content string
    IsError bool
}
```

Tools accept `map[string]any` args and return `*ToolResult`. Most have
no external dependencies to mock; `bash.go` uses `exec.CommandContext`
which can be tested with a real `bash -c "echo hello"`.

## Commands you will need

| Purpose   | Command                                              | Expected on success |
|-----------|------------------------------------------------------|---------------------|
| Build     | `cd xor && go build ./...`                           | exit 0               |
| Test new  | `cd xor && go test ./xor-agent/tools/ -v`           | all pass             |
| Test all  | `cd xor && go test ./...`                            | all pass             |
| Coverage  | `cd xor && go test ./xor-agent/tools/ -cover`       | ≥ 70% statement coverage |
| Race      | `cd xor && go test -race ./xor-agent/tools/`        | no data races        |

## Scope

**In scope** (create all of these):

- `xor-agent/tools/bash_test.go`
- `xor-agent/tools/read_test.go`
- `xor-agent/tools/write_test.go`
- `xor-agent/tools/edit_test.go`
- `xor-agent/tools/grep_test.go`
- `xor-agent/tools/find_test.go`
- `xor-agent/tools/ls_test.go`
- `xor-agent/tools/mutation_queue_test.go`
- `xor-agent/tools/registry_test.go`
- `xor-agent/tools/truncation_test.go`

**Out of scope**:

- Any changes to the production tool source files (this plan adds tests
  only). If a test reveals a real bug, file a follow-up plan
- New test helpers in `xor-agent/tools/testutil/` (use `t.TempDir()` and
  stdlib only)
- Integration tests that exercise the agent loop end-to-end (covered by
  Plan 002's RPC test and a future end-to-end test)
- Performance benchmarks (defer; the audit did not flag perf in this pkg)
- The `xor-cli` modes that use these tools (separate plan)

## Git workflow

- Branch: `test/tools-package`
- One commit: `test(tools): add unit tests for all tools, mutation queue, registry, truncation`
- Do NOT push or open a PR

## Steps

For each tool, follow this pattern. The example shows `read_test.go`; apply
the same shape to the others.

### Step 1: Bash test (`bash_test.go`)

Test cases (table-driven):

1. Valid command `echo hello` → `Content: "hello\n"`, `IsError: false`
2. Missing `command` arg → `IsError: true`
3. Non-string `command` arg → `IsError: true`
4. Command that exits non-zero (`false`) → `IsError: true`, error in
   Content
5. Command exceeding timeout (`sleep 5` with `timeout: 1`) → `IsError: true`,
   contains "timed out"
6. Streaming path: pass a context with a `WithUpdateCallback` set and
   assert the callback receives `output` events

Use `t.TempDir()` is not needed for bash — just use real `bash -c` with
deterministic commands.

**Verify**: `cd xor && go test ./xor-agent/tools/ -run TestBash -v` → PASS

### Step 2: Read test (`read_test.go`)

Test cases:

1. Existing small file → `Content` matches file contents
2. Non-existent file → `IsError: true`
3. Missing `path` arg → `IsError: true`
4. Large file (>50KB) → output is truncated, contains truncation notice
5. File with UTF-8 content → exact bytes preserved (catches the byte
   truncation bug from CORRECTNESS-02 if it's also in this code path)

**Verify**: `cd xor && go test ./xor-agent/tools/ -run TestRead -v` → PASS

### Step 3: Write test (`write_test.go`)

Test cases:

1. New file in `t.TempDir()` → file exists with content
2. Overwrite existing file → content replaced
3. Missing `path` arg → `IsError: true`
4. Write to nested non-existent dir → `IsError: true` OR auto-mkdir
   (match whatever the current behavior is — don't change it in this plan)
5. Write with `mode: append` (if supported) → file grows

**Verify**: `cd xor && go test ./xor-agent/tools/ -run TestWrite -v` → PASS

### Step 4: Edit test (`edit_test.go`)

Test cases:

1. `old_text` present, `new_text` provided → file contains new_text, not
   old_text
2. `old_text` not present → `IsError: true`
3. `old_text` appears multiple times → `IsError: true` (ambiguous; require
   `replace_all: true`)
4. `replace_all: true` with multiple matches → all replaced
5. Missing args → `IsError: true`

**Verify**: `cd xor && go test ./xor-agent/tools/ -run TestEdit -v` → PASS

### Step 5: Grep test (`grep_test.go`)

Test cases:

1. Pattern that matches → returns matching lines with line numbers
2. Pattern that doesn't match → `Content: ""` or "no matches"
3. Regex special chars (e.g., `\b`) → handled correctly
4. `path` arg defaults to cwd (or document the default)
5. `include` glob filter respected
6. Large result set truncated to MaxLines/MaxBytes

**Verify**: `cd xor && go test ./xor-agent/tools/ -run TestGrep -v` → PASS

### Step 6: Find test (`find_test.go`)

Test cases:

1. Glob `*.go` → returns .go files only
2. Empty result for no matches
3. Recursive search (default?)
4. `type: file|dir` filter respected
5. Symlink handling (follow / don't follow — match current behavior)

**Verify**: `cd xor && go test ./xor-agent/tools/ -run TestFind -v` → PASS

### Step 7: Ls test (`ls_test.go`)

Test cases:

1. Existing dir → list of entries
2. Non-existent dir → `IsError: true`
3. Empty dir → empty content
4. Missing `path` → defaults to cwd
5. `show_hidden: true` includes dotfiles

**Verify**: `cd xor && go test ./xor-agent/tools/ -run TestLs -v` → PASS

### Step 8: Mutation queue concurrency test (`mutation_queue_test.go`)

The `MutationQueue` is the most concurrency-sensitive code in the package.
Test:

1. Enqueue N items; consume them in order (FIFO)
2. Concurrent producers: 10 goroutines enqueue 100 items each; assert
   all 1000 are consumed and counted
3. Close + drain: enqueue, close, drain returns all items
4. Use `-race` to catch data races

```go
func TestMutationQueueConcurrentProducers(t *testing.T) {
    q := NewMutationQueue()
    const G, N = 10, 100
    var wg sync.WaitGroup
    for g := 0; g < G; g++ {
        wg.Add(1)
        go func(id int) {
            defer wg.Done()
            for i := 0; i < N; i++ {
                q.Enqueue(fmt.Sprintf("g%d-i%d", id, i))
            }
        }(g)
    }
    wg.Wait()
    q.Close()
    seen := 0
    for range q.Items() {
        seen++
    }
    if seen != G*N { t.Fatalf("got %d, want %d", seen, G*N) }
}
```

**Verify**: `cd xor && go test -race ./xor-agent/tools/ -run TestMutationQueue -v` → PASS

### Step 9: Registry test (`registry_test.go`)

Test cases:

1. Register a tool → lookup by name returns it
2. Lookup non-existent → nil, false
3. List all registered tools
4. Two tools with the same name → second registration overwrites (or
   returns error — match current behavior)

**Verify**: `cd xor && go test ./xor-agent/tools/ -run TestRegistry -v` → PASS

### Step 10: Truncation test (`truncation_test.go`)

This is the file that has the byte-truncation bug from CORRECTNESS-02.
Test:

1. Content under MaxBytes → returned unchanged, `truncated: false`
2. Content over MaxBytes → truncated to MaxBytes
3. Content over MaxLines → truncated to MaxLines
4. **UTF-8 boundary test**: content where byte 50000 falls inside a
   multi-byte rune → assert the truncated output is valid UTF-8
   (`utf8.ValidString`)
5. Notice appended when truncated

**Verify**: `cd xor && go test ./xor-agent/tools/ -run TestTruncate -v` → PASS

### Step 11: Run full test suite with coverage and race detector

**Verify**: `cd xor && go test -race -cover ./xor-agent/tools/` → all pass, coverage ≥ 70%

### Step 12: Commit

Stage only the new test files in `xor-agent/tools/`.

**Verify**: `git show HEAD --stat` → 10 new files, no production code changes

## Test plan

- 10 new `_test.go` files (one per source file)
- Each file uses table-driven tests with `t.Run(name, ...)` subtests
- Mutation queue uses `go test -race` and concurrent goroutines
- Use `t.TempDir()` for file-tool tests (auto-cleaned)
- Don't add external dependencies; stdlib only

## Done criteria

- [ ] `cd xor && go build ./...` exits 0
- [ ] `cd xor && go vet ./...` exits 0
- [ ] `cd xor && go test -race ./xor-agent/tools/` exits 0
- [ ] Coverage report shows ≥ 70% statement coverage for the package
- [ ] `ls xor-agent/tools/*_test.go | wc -l` returns ≥ 10
- [ ] No production source files modified
- [ ] Bead `caloric-mf4` closed at session end

## STOP conditions

- A test reveals a real bug (test fails because the production code is
  wrong, not because the test is wrong). STOP and report — do not "fix"
  the production code in this plan; file a follow-up bead.
- The `ToolDefinition` interface changes are needed to make the code
  testable (e.g., the `Execute` function is unexported or wired to a
  global registry at init time). STOP and propose a refactor plan.
- Coverage is < 70% but the remaining code is in unreachable branches
  (e.g., defensive error paths). Document the gaps in the test plan
  comments and proceed; do not chase 100%.

## Maintenance notes

- The UTF-8 boundary test in `truncation_test.go` is a regression test
  for the byte-truncation bug in CORRECTNESS-02. **Run that test before
  the fix from a future plan lands** to confirm it fails on current code,
  then passes after the fix.
- The `MutationQueue` test pattern (concurrent producers, count-then-close)
  is reusable; copy it to `xor-agent/session/store_jsonl_test.go` when
  Plan 002 (or a future session store plan) adds concurrency tests.
- When Plan 004 lands `BashPolicy` and `WithBashPolicy`, update
  `bash_test.go` to import and exercise the policy. The current
  `bash_test.go` from this plan can stay (it tests `BashTool()` without
  policy); add a second test function for the policy variant.
