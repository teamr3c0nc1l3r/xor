// Package skills provides skill discovery and loading for the xor agent.
// Skills are markdown files with YAML frontmatter that describe the agent's
// capabilities and behavior. They are discovered from well-known directories
// and can be injected into the system prompt.
package skills

// Skill represents a skill defined in a SKILL.md file.
// Skills provide structured instructions that are injected into the agent's
// system prompt to configure its behavior for specific tasks.
type Skill struct {
	// Name is the skill identifier, derived from the parent directory name.
	Name string

	// Description is a human-readable summary of what the skill does.
	Description string

	// Path is the absolute filesystem path to the SKILL.md file.
	Path string

	// Content holds the full text of the SKILL.md file, including any YAML
	// frontmatter. The frontmatter is also parsed into Frontmatter.
	Content string

	// Frontmatter contains the parsed YAML key-value pairs from between the
	// opening and closing --- markers at the top of SKILL.md.
	Frontmatter map[string]any
}
