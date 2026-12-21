// Package fs provides filesystem helpers for park.
package fs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ExpandPath expands a leading `~` or `$HOME` in path using the user's home
// directory. It returns the path unchanged if no expansion is needed.
func ExpandPath(path string) (string, error) {
	if !strings.HasPrefix(path, "~") && !strings.HasPrefix(path, "$HOME") {
		return path, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		home = os.Getenv("HOME")
		if home == "" {
			return "", fmt.Errorf("cannot expand home in path %q: %w", path, err)
		}
	}

	if after, ok := strings.CutPrefix(path, "~"); ok {
		return home + after, nil
	}
	if after, ok := strings.CutPrefix(path, "$HOME"); ok {
		return home + after, nil
	}
	return path, nil
}

// ExpandPathInRoot expands a leading `~` or `$HOME` in path and resolves a
// relative path against root. An absolute path (after expansion) is returned
// unchanged, so a portable config can mix root-relative entries such as
// "_inbox" with absolute ones. This is what keeps a relative category path
// anchored to the park root instead of the process working directory.
func ExpandPathInRoot(root, path string) (string, error) {
	expanded, err := ExpandPath(path)
	if err != nil {
		return "", err
	}
	if expanded == "" || filepath.IsAbs(expanded) {
		return expanded, nil
	}
	return filepath.Join(root, expanded), nil
}
