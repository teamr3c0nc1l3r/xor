---
type: source
title: "Observation: Tool system: mutation queue + progress streaming"
slug: obs-2026-06-07-tool-system-mutation-queue-progress-streaming
status: observation
created: 2026-06-07
updated: 2026-06-07
relevance: high
observed_at: 2026-06-07T18:09:41.561Z
tags: ["tools", "mutation-queue", "progress-streaming"]
source_context: "Implementing tool system improvements for xor agent: file mutation queue, progress streaming via OnUpdate, and wiring into write/edit/bash tools"
---
# ⭐ Observation: Tool system: mutation queue + progress streaming
Implemented three tool system improvements:

1. **mutation_queue.go** — New file with `MutationQueue` struct for per-file serialization. Uses buffered channels (cap 1) per path. Operations on the same file serialize; different files run in parallel. Exposes `Acquire(path)`, `Release(path)`, and `WithFileLock(path, fn)` convenience. Package-level `DefaultMutationQueue` singleton shared by write and edit tools.

2. **types.go** — Added `ToolUpdateEvent` struct (Type, Message, Progress fields) and `OnUpdate func(ToolUpdateEvent)` field to `ToolDefinition`. Added context helpers `WithUpdateCallback()` and `GetUpdateCallback()` so tools can stream progress without changing the Execute signature.

3. **write.go / edit.go** — Both tools now wrap their file operations with `DefaultMutationQueue.WithFileLock()` to prevent concurrent file corruption.

4. **bash.go** — When an update callback is available in the context (set by agent loop), uses StdoutPipe/StderrPipe + bufio.Scanner to stream lines in real-time via the callback, then falls back to CombinedOutput for the non-streaming path. Callback fires for each output line and a final "done" event with Progress=1.0.

5. **agent.go** — `executeOneTool` wraps the context with `tools.WithUpdateCallback(ctx, td.OnUpdate)` before calling Execute, so tool streaming callbacks are connected through the context chain.

Build passes clean, all tests pass.
*Relevance: high*

*Context: Implementing tool system improvements for xor agent: file mutation queue, progress streaming via OnUpdate, and wiring into write/edit/bash tools*

*Tags: tools mutation-queue progress-streaming*
---
*Observed: 2026-06-07T18:09:41.561Z*