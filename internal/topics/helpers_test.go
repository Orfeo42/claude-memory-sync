package topics_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/topics"
)

const (
	appEntry = "projects/HOME-dev-app/memory/keycloak-init.md"
	appOther = "projects/HOME-dev-app/memory/tokens.md"
	libEntry = "projects/HOME-dev-lib/memory/audience.md"
)

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
}

func workTree(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, entry := range []string{appEntry, appOther, libEntry, "projects/HOME-dev-app/memory/MEMORY.md"} {
		writeFile(t, dir, entry, "entry\n")
	}
	return dir
}

func saveTopic(t *testing.T, dir string, topic topics.Topic) {
	t.Helper()
	writeFile(t, dir, topics.Path(topic.Slug), string(topic.Marshal()))
}

func mustLoad(t *testing.T, dir string) map[string]topics.Topic {
	t.Helper()
	loaded, err := topics.Load(dir)
	require.NoError(t, err)
	return loaded
}
