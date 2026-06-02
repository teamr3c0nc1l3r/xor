---
type: concept
status: draft
created: 2026-05-29
layer: agent
parent: caloric-agent
---

# caloric-agent: File Tracking

**Layer:** [[caloric-agent]] (Agent Framework)
**Source:** [[pi-feature-spec]] §20 — File Tracking

Tracks which files were read and modified during each compaction or branch switch, accumulated across the session.

## Data Structure

```go
type FileOps struct {
    ReadFiles     []string `json:"readFiles"`
    ModifiedFiles []string `json:"modifiedFiles"`
}
```

## Extraction

File operations are extracted from:
1. Tool call arguments in messages being summarized
2. Previous compaction/branch summary `details` (if any)

## Accumulation

```go
func accumulateFileOps(entries []SessionEntry, previous FileOps) FileOps {
    ops := previous
    for _, entry := range entries {
        // Extract read/modified from tool calls
        // Merge into ops (deduplicate)
    }
    return ops
}
```

## Usage

- Preserved across multiple compaction rounds
- Included in structured summary output
- Helps LLM understand which files are relevant

## References

- [[pi-feature-spec]] §20
- [[caloric-compaction]]
- [[caloric-session-management]]
