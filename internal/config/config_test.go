package config

import (
	"path/filepath"
	"testing"
)

func TestResolveIsolatedDir(t *testing.T) {
	got, err := ResolveIsolatedDir("/Users/alice/Documents")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := filepath.Join("/Users/alice/Documents", IsolatedSubdir)
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	// Already ends with ModelLens-Data should not double-nest
	got2, err := ResolveIsolatedDir(want)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got2 != want {
		t.Fatalf("got %q, want %q", got2, want)
	}

	badPaths := []string{"", "/", "/System", "/etc", "/etc/ssh", "/usr", "/bin", "/var", "relative/path", "/Users/alice/../bob"}
	for _, p := range badPaths {
		if _, err := ResolveIsolatedDir(p); err == nil {
			t.Errorf("expected error for %q, got nil", p)
		}
	}
}
