package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const IsolatedSubdir = "ModelLens-Data"

var forbiddenRoots = map[string]bool{
	"":        true,
	"/":       true,
	"/System": true,
	"/etc":    true,
	"/usr":    true,
	"/bin":    true,
	"/sbin":   true,
	"/var":    true,
	"/dev":    true,
	"/proc":   true,
	"/sys":    true,
	"/Library": true,
}

var ErrInvalidDir = errors.New("invalid data directory: must be a user-level absolute path without '..'")

// ResolveIsolatedDir validates the supplied root directory and ensures data is
// placed inside a dedicated ModelLens-Data subdirectory to prevent polluting
// the user's original directory.
func ResolveIsolatedDir(root string) (string, error) {
	trimmed := strings.TrimSpace(root)
	if trimmed == "" {
		return "", ErrInvalidDir
	}
	// Reject raw traversal segments before cleaning
	for _, seg := range strings.Split(strings.ReplaceAll(trimmed, "\\", "/"), "/") {
		if seg == ".." {
			return "", ErrInvalidDir
		}
	}
	if !filepath.IsAbs(trimmed) {
		return "", ErrInvalidDir
	}

	cleaned := filepath.Clean(trimmed)
	// Reject forbidden system roots (exact match or direct subdir check for critical dirs)
	if forbiddenRoots[cleaned] {
		return "", ErrInvalidDir
	}
	for _, sys := range []string{"/System/", "/etc/", "/usr/", "/bin/", "/sbin/", "/dev/", "/proc/", "/sys/"} {
		if strings.HasPrefix(cleaned, sys) {
			return "", ErrInvalidDir
		}
	}

	if filepath.Base(cleaned) == IsolatedSubdir {
		return cleaned, nil
	}
	return filepath.Join(cleaned, IsolatedSubdir), nil
}

// DefaultRootDir returns ~/Documents when available, falling back to the
// current working directory.
func DefaultRootDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		docs := filepath.Join(home, "Documents")
		if info, err := os.Stat(docs); err == nil && info.IsDir() {
			return docs
		}
		return home
	}
	if cwd, err := os.Getwd(); err == nil && cwd != "" {
		return cwd
	}
	return "/tmp"
}

// EnsureDir creates the isolated directory if it does not exist.
func EnsureDir(root string) (string, error) {
	isolated, err := ResolveIsolatedDir(root)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(isolated, 0o755); err != nil {
		return "", err
	}
	return isolated, nil
}
