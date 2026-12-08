package topics_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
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
	notes := make([]topics.Ref, 0, len(topic.Entries))
	for _, entry := range topic.Entries {
		notes = append(notes, topics.Ref{Target: entry})
	}
	writeFile(t, dir, topics.Path(topic.Slug), string(topic.Render(topics.View{Notes: notes})))
	all := mustLoad(t, dir)
	for slug, loaded := range all {
		view := topics.View{}
		for _, child := range slices.Sorted(maps.Keys(all)) {
			if all[child].Parent == slug {
				view.Children = append(view.Children, topics.Ref{Target: child, Description: all[child].Description})
			}
		}
		for _, entry := range loaded.Entries {
			view.Notes = append(view.Notes, topics.Ref{Target: entry})
		}
		writeFile(t, dir, topics.Path(slug), string(loaded.Render(view)))
	}
	writeFile(t, dir, topics.IndexPath(), string(topics.Index(all)))
}

func readFile(t *testing.T, dir, rel string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	require.NoError(t, err)
	return string(content)
}

func mustLoad(t *testing.T, dir string) map[string]topics.Topic {
	t.Helper()
	loaded, err := topics.Load(dir)
	require.NoError(t, err)
	return loaded
}
