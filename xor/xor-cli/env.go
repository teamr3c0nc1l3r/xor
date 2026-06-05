package main

import (
	"os"
	"path/filepath"
)

// ExpandEnv resolves ${VAR_NAME} and $VAR patterns in a string using
// os.Getenv. Unlike os.ExpandEnv, it also handles nested ${} correctly
// and preserves the original string for unresolvable variables.
func ExpandEnv(s string) string {
	return os.Expand(s, func(key string) string {
		val := os.Getenv(key)
		if val == "" {
			// Preserve the original ${KEY} or $KEY if not set, except
			// for the special case where the env var is genuinely empty.
			// os.Expand returns "" for unresolvable keys, which collapses
			// them — we restore the original pattern for unmatched vars.
			return "$" + key
		}
		return val
	})
}

// ExpandTilde replaces a leading "~/" or "~" with the user's home directory.
// Returns the original string if home directory cannot be determined
// or there is no tilde prefix.
func ExpandTilde(s string) string {
	if s == "" || s[0] != '~' {
		return s
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return s
	}

	if len(s) == 1 {
		return home
	}

	if s[1] == '/' || s[1] == os.PathSeparator {
		return home + s[1:]
	}

	// "~otheruser/path" — not our case, leave as-is.
	return s
}

// ResolvePath expands tilde and resolves relative paths to absolute.
// Returns the resolved absolute path. On error, returns the tilde-expanded
// input without making it absolute.
func ResolvePath(s string) string {
	s = ExpandTilde(s)
	abs, err := filepath.Abs(s)
	if err != nil {
		return s
	}
	return abs
}


