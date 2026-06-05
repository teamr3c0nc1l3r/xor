package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// ---------------------------------------------------------------------------
// Constants
// ---------------------------------------------------------------------------

// skillDirSuffix is the glob suffix for SKILL.md discovery.
const skillDirSuffix = string(filepath.Separator) + "SKILL.md"

// searchPaths returns the directories to search for skill directories,
// in priority order (first match wins when picking a skill by name).
func searchPaths() []string {
	home, _ := os.UserHomeDir()
	return []string{
		filepath.Join(home, ".agents", "skills"),
		".agents", "skills",
		filepath.Join(home, ".xor", "skills"),
		".xor", "skills",
	}
}

// skillParentDirs resolves search path entries to concrete directories
// that exist on disk.
func skillParentDirs() []string {
	var dirs []string
	for _, p := range searchPaths() {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			dirs = append(dirs, p)
		}
	}
	return dirs
}

// ---------------------------------------------------------------------------
// SkillLoader
// ---------------------------------------------------------------------------

// SkillLoader discovers and loads skill files from well-known directories.
type SkillLoader struct {
	// discovered tracks whether discovery has been run at least once.
	discovered bool

	// skills caches the most recent discovery result.
	skills []Skill

	// names maps name -> Skill for quick lookup.
	names map[string]Skill
}

// NewSkillLoader creates a new SkillLoader. The discovery is lazy —
// no filesystem I/O happens until DiscoverSkills or Get is called.
func NewSkillLoader() *SkillLoader {
	return &SkillLoader{
		names: make(map[string]Skill),
	}
}

// DiscoverSkills scans all skill directories and returns the discovered
// skills. Results are cached; subsequent calls return the same slice
// unless ForceDiscovery is called first.
func (l *SkillLoader) DiscoverSkills() ([]Skill, error) {
	if l.discovered {
		return l.skills, nil
	}

	var found []Skill
	dirs := skillParentDirs()

	for _, parent := range dirs {
		entries, err := os.ReadDir(parent)
		if err != nil {
			continue // skip unreadable dirs
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			skillDir := filepath.Join(parent, entry.Name())
			skillPath := filepath.Join(skillDir, "SKILL.md")
			if _, err := os.Stat(skillPath); err != nil {
				continue // no SKILL.md in this directory
			}

			skill, err := loadSkill(skillDir, skillPath)
			if err != nil {
				// Log but don't fail — skip malformed skills.
				fmt.Fprintf(os.Stderr, "xor-agent/skills: warning: skipping skill %q: %v\n", entry.Name(), err)
				continue
			}
			// If we already have a skill with this name from a higher-priority
			// path, skip this one.
			if _, exists := l.names[skill.Name]; exists {
				continue
			}
			l.names[skill.Name] = skill
			found = append(found, skill)
		}
	}

	l.skills = found
	l.discovered = true
	return found, nil
}

// ForceDiscovery clears the cache and re-discovers all skills on the
// next call to DiscoverSkills.
func (l *SkillLoader) ForceDiscovery() {
	l.discovered = false
	l.skills = nil
	l.names = make(map[string]Skill)
}

// Get returns the named skill. Returns nil if no skill with that name
// was found during discovery.
func (l *SkillLoader) Get(name string) *Skill {
	if !l.discovered {
		return nil
	}
	s, ok := l.names[name]
	if !ok {
		return nil
	}
	return &s
}

// FullContent loads and returns the complete content of the given skill's
// SKILL.md file. The result is cached on the Skill struct after the first
// load.
func (l *SkillLoader) FullContent(skill Skill) (string, error) {
	if skill.Content != "" {
		return skill.Content, nil
	}
	data, err := os.ReadFile(skill.Path)
	if err != nil {
		return "", fmt.Errorf("reading skill %q: %w", skill.Name, err)
	}
	return string(data), nil
}

// InjectDescriptions appends formatted skill descriptions to the system
// prompt, one per line. Each line has the format "  - <name>: <description>".
// The result is appended after a "Available skills:" header.
func (l *SkillLoader) InjectDescriptions(skills []Skill, systemPrompt string) string {
	if len(skills) == 0 {
		return systemPrompt
	}

	var b strings.Builder
	b.WriteString(systemPrompt)
	b.WriteString("\n\nAvailable skills:\n")
	for _, s := range skills {
		b.WriteString(fmt.Sprintf("  - %s: %s\n", s.Name, s.Description))
	}
	return b.String()
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// loadSkill reads a SKILL.md file from disk and parses it into a Skill.
func loadSkill(skillDir, skillPath string) (Skill, error) {
	data, err := os.ReadFile(skillPath)
	if err != nil {
		return Skill{}, fmt.Errorf("reading %s: %w", skillPath, err)
	}

	name := filepath.Base(skillDir)
	content := string(data)
	frontmatter := parseFrontmatter(content)

	// Extract Description from frontmatter; fall back to name.
	desc := name
	if d, ok := frontmatter["description"]; ok {
		if s, ok := d.(string); ok && s != "" {
			desc = s
		}
	}

	return Skill{
		Name:        name,
		Description: desc,
		Path:        skillPath,
		Content:     content,
		Frontmatter: frontmatter,
	}, nil
}

// parseFrontmatter extracts YAML frontmatter from a markdown string.
// Frontmatter is delimited by --- markers at the very start of the file.
// Returns an empty map if no frontmatter is found or parsing fails.
func parseFrontmatter(content string) map[string]any {
	result := make(map[string]any)

	// Must start with ---
	if !strings.HasPrefix(content, "---") {
		return result
	}

	// Find the closing ---
	rest := content[3:]
	endIdx := strings.Index(rest, "\n---")
	if endIdx < 0 {
		// Try end of string
		endIdx = strings.Index(rest, "---")
		if endIdx < 0 {
			return result
		}
	}

	frontmatter := rest[:endIdx]
	if err := yaml.Unmarshal([]byte(frontmatter), &result); err != nil {
		return make(map[string]any)
	}
	return result
}
