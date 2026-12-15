package lift

import (
	"os"
	"path/filepath"
	"testing"

	"claude-memory-sync/internal/layout"
)

var (
	noteApp  = layout.Note("HOME-dev-app", "deploy.md")
	noteLib  = layout.Note("HOME-dev-lib", "release.md")
	noteApp2 = layout.Note("HOME-dev-app", "other.md")
)

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newWorkDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, note := range []string{noteApp, noteLib, noteApp2} {
		writeFile(t, dir, note, "note of alice\n")
	}
	return dir
}

func facts(dir string) Facts {
	return Facts{
		WorkDir: dir,
		Notes:   map[string]bool{noteApp: true, noteLib: true, noteApp2: true},
	}
}

func skillContent(name string) []byte {
	return []byte("---\nname: " + name + "\ndescription: does a thing\n---\nbody\n")
}
