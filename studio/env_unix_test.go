//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMergePathEntriesPreservesOrderAndDeduplicates(t *testing.T) {
	existing := map[string]bool{
		"/opt/homebrew/bin":    true,
		"/Users/demo/.ega/cli": true,
	}
	got := mergePathEntries(
		"/usr/bin:/bin:/opt/homebrew/bin",
		[]string{"/Users/demo/.ega/cli", "/opt/homebrew/bin", "/nonexistent/bin"},
		func(p string) bool { return existing[p] },
	)
	want := strings.Join([]string{"/usr/bin", "/bin", "/opt/homebrew/bin", "/Users/demo/.ega/cli"}, string(os.PathListSeparator))
	if got != want {
		t.Fatalf("mergePathEntries() = %q, want %q", got, want)
	}
}

func TestDefaultUnixToolDirsIncludesEGAAndHomebrewOnDarwin(t *testing.T) {
	dirs := defaultUnixToolDirs("darwin", "/Users/demo", "/Users/demo/.ega")
	joined := strings.Join(dirs, "\n")
	for _, want := range []string{
		filepath.Join("/Users/demo/.ega", "cli"),
		filepath.Join("/Users/demo", ".local", "bin"),
		"/opt/homebrew/bin",
		"/usr/local/bin",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("defaultUnixToolDirs missing %q in %v", want, dirs)
		}
	}
}

func TestStudioMenuOnlyEnabledOnDarwin(t *testing.T) {
	if studioMenu("darwin") == nil {
		t.Fatal("expected non-nil application menu on darwin")
	}
	if studioMenu("windows") != nil {
		t.Fatal("expected nil application menu on windows")
	}
	if studioMenu("linux") != nil {
		t.Fatal("expected nil application menu on linux")
	}
}
