package opencodego

import "os"

// GetAPIKey returns the API key for OpenCode Go.
// It reads from OPENCODE_GO_API_KEY first, then falls back to XOR_OPENCODE_KEY.
// Returns empty string if neither variable is set.
func GetAPIKey() string {
	if k := os.Getenv("OPENCODE_GO_API_KEY"); k != "" {
		return k
	}
	return os.Getenv("XOR_OPENCODE_KEY")
}
