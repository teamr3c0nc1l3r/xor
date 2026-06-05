package session

// ---------------------------------------------------------------------------
// Tree navigation
// ---------------------------------------------------------------------------
//
// Entries in a Session form a tree via ParentID links. Entries with an empty
// ParentID are roots. A simple linear session has one root (the session_header
// entry) with messages linked in a chain. Branches occur when entries share
// the same ParentID — only one branch was continued (the LeafID), and the
// rest are "abandoned branches" candidates for compaction summarization.
//
// The TreeBuilder provides utilities to navigate this tree:
//
//	tb := NewTreeBuilder(session.Entries)
//	ancestors := tb.Ancestors("e_1234")       // path from root to entry
//	branch := tb.Branch("e_1234")              // ancestors + the entry
//	children := tb.Children("e_1234")          // direct children
//	abandoned := tb.AbandonedBranches("e_end") // branches not on the main path

// TreeBuilder provides tree navigation over a flat list of entries.
type TreeBuilder struct {
	entries    []Entry
	byParent   map[SessionID][]Entry // parentID → child entries
	byID       map[SessionID]Entry   // ID → entry lookup
}

// NewTreeBuilder creates a TreeBuilder from a session's entries.
// It builds the parent-child index for O(1) lookups.
func NewTreeBuilder(entries []Entry) *TreeBuilder {
	tb := &TreeBuilder{
		entries:  entries,
		byParent: make(map[SessionID][]Entry),
		byID:     make(map[SessionID]Entry),
	}
	for _, e := range entries {
		tb.byID[e.ID] = e
		if e.ID != "" {
			tb.byParent[e.ParentID] = append(tb.byParent[e.ParentID], e)
		}
	}
	return tb
}

// Roots returns entries with no parent (or empty ParentID). In a well-formed
// session this is typically just the session_header entry.
func (tb *TreeBuilder) Roots() []Entry {
	return tb.byParent[""]
}

// Ancestors returns entries from root to the parent of the given entry ID
// (exclusive of the entry itself). Returns nil if the entry is not found.
func (tb *TreeBuilder) Ancestors(entryID SessionID) []Entry {
	if entryID == "" {
		return nil
	}
	entry, ok := tb.byID[entryID]
	if !ok {
		return nil
	}
	return tb.collectAncestors(entry)
}

// Branch returns all entries from root to the given entry ID (inclusive).
// Returns nil if the entry is not found.
func (tb *TreeBuilder) Branch(entryID SessionID) []Entry {
	if entryID == "" {
		return nil
	}
	entry, ok := tb.byID[entryID]
	if !ok {
		return nil
	}
	ancestors := tb.collectAncestors(entry)
	return append(ancestors, entry)
}

// Children returns the direct children of an entry. Returns nil if the entry
// has no children or is not found. An empty slice means the entry exists but
// has no children.
func (tb *TreeBuilder) Children(entryID SessionID) []Entry {
	return tb.byParent[entryID]
}

// AbandonedBranches returns all branches that do not contain the given
// leafEntryID. These are branches that were forked but not continued,
// making them candidates for compaction summarization.
//
// The algorithm walks the tree from all roots. Following the path from any
// node that leads through leafEntryID is the "active path"; any subtree that
// diverges from the active path is an abandoned branch.
func (tb *TreeBuilder) AbandonedBranches(leafEntryID SessionID) [][]Entry {
	if leafEntryID == "" {
		return nil
	}

	// Build the set of entry IDs on the active path (root → leaf).
	activePath := tb.Branch(leafEntryID)
	if activePath == nil {
		return nil
	}
	onPath := make(map[SessionID]bool, len(activePath))
	for _, e := range activePath {
		onPath[e.ID] = true
	}

	// Walk the tree from roots. Any child whose parent is on the path but
	// who is not themselves on the path is the root of an abandoned branch.
	var abandoned [][]Entry
	for _, root := range tb.Roots() {
		tb.collectAbandoned(root, onPath, &abandoned)
	}
	return abandoned
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// collectAncestors walks from the given entry up to root, returning the path
// in root-to-entry order (exclusive of the entry itself).
func (tb *TreeBuilder) collectAncestors(entry Entry) []Entry {
	var path []Entry
	current := entry
	for {
		if current.ParentID == "" {
			break
		}
		parent, ok := tb.byID[current.ParentID]
		if !ok {
			break
		}
		path = append([]Entry{parent}, path...) // prepend
		current = parent
	}
	return path
}

// collectAbandoned recursively finds abandoned branches under node.
// A child is abandoned if it is not on the active path.
func (tb *TreeBuilder) collectAbandoned(node Entry, onPath map[SessionID]bool, result *[][]Entry) {
	children := tb.byParent[node.ID]
	for _, child := range children {
		if onPath[child.ID] {
			// This child is on the active path — recurse into it.
			tb.collectAbandoned(child, onPath, result)
		} else {
			// This child is NOT on the active path — it's an abandoned branch.
			// Collect all descendants of this child.
			branch := tb.collectSubtree(child)
			*result = append(*result, branch)
		}
	}
}

// collectSubtree returns this entry and all its descendants in DFS order.
func (tb *TreeBuilder) collectSubtree(root Entry) []Entry {
	var result []Entry
	var walk func(id SessionID)
	walk = func(id SessionID) {
		for _, child := range tb.byParent[id] {
			result = append(result, child)
			walk(child.ID)
		}
	}
	result = append(result, root)
	walk(root.ID)
	return result
}
