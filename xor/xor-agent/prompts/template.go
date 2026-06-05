// Package prompts provides prompt template discovery, loading, and expansion
// for the xor agent. Templates are markdown files stored in well-known
// directories and support positional argument expansion ($1, $2, $@).
package prompts

// PromptTemplate represents a prompt template loaded from a markdown file.
// Templates support positional argument substitution for flexible reuse.
type PromptTemplate struct {
	// Name is the template identifier, derived from the file name (without
	// the .md extension).
	Name string

	// Content is the full text of the template file. It may contain $1, $2,
	// $@ placeholders for positional argument expansion.
	Content string

	// Description is a human-readable summary of what the template does.
	Description string
}
