package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ---------------------------------------------------------------------------
// @file argument processing
// ---------------------------------------------------------------------------

// collectFileContext scans os.Args[1:] for arguments starting with "@" and
// reads the referenced file contents. It returns the combined file context
// string (empty if no @file arguments were found).
//
// Supports @filename, @./relative/path, and @/absolute/path.
// File read errors produce a warning on stderr and the file is skipped.
func collectFileContext() string {
	var blocks []string

	for _, arg := range os.Args[1:] {
		if !strings.HasPrefix(arg, "@") {
			continue
		}
		filename := arg[1:]
		if filename == "" {
			fmt.Fprintln(os.Stderr, "xor: warning: empty @ argument (use @filename)")
			continue
		}

		content, err := os.ReadFile(filename)
		if err != nil {
			fmt.Fprintf(os.Stderr, "xor: warning: cannot read @file %q: %v\n", filename, err)
			continue
		}

		absPath, err := filepath.Abs(filename)
		if err != nil {
			absPath = filename
		}

		blocks = append(blocks,
			fmt.Sprintf("==== %s ====\n%s", absPath, string(content)))
	}

	return strings.Join(blocks, "\n\n")
}

// isAtFileArg returns true if the argument is an @file reference.
func isAtFileArg(arg string) bool {
	return strings.HasPrefix(arg, "@") && len(arg) > 1
}
