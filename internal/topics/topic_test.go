package topics_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/topics"
)

const designDoc = `---
name: keycloak
description: Keycloak realms, clients, tokens and the admin API
metadata:
  type: topic
---

Parent: [[identity]]

## Entries

- projects/HOME-dev-app/memory/keycloak-init.md
- projects/HOME-dev-lib/memory/audience.md
`

func TestPath(t *testing.T) {
	t.Run("builds repo relative path", func(t *testing.T) {
		assert.Equal(t, "topics/keycloak.md", topics.Path("keycloak"))
	})
}

func TestValidSlug(t *testing.T) {
	t.Run("accepts lower case with dashes", func(t *testing.T) {
		assert.True(t, topics.ValidSlug("go-testing-2"))
	})

	t.Run("rejects empty", func(t *testing.T) {
		assert.False(t, topics.ValidSlug(""))
	})

	t.Run("rejects upper case", func(t *testing.T) {
		assert.False(t, topics.ValidSlug("Go"))
	})

	t.Run("rejects leading dash", func(t *testing.T) {
		assert.False(t, topics.ValidSlug("-go"))
	})

	t.Run("rejects double dash", func(t *testing.T) {
		assert.False(t, topics.ValidSlug("a--b"))
	})

	t.Run("rejects path separator", func(t *testing.T) {
		assert.False(t, topics.ValidSlug("a/b"))
	})

	t.Run("accepts 60 chars and rejects 61", func(t *testing.T) {
		assert.True(t, topics.ValidSlug(strings.Repeat("a", 60)))
		assert.False(t, topics.ValidSlug(strings.Repeat("a", 61)))
	})
}

func TestParse(t *testing.T) {
	t.Run("parses the design document", func(t *testing.T) {
		topic, err := topics.Parse("keycloak", []byte(designDoc))
		require.NoError(t, err)
		assert.Equal(t, "Keycloak realms, clients, tokens and the admin API", topic.Description)
		assert.Equal(t, "identity", topic.Parent)
		assert.Equal(t, []string{appEntry, libEntry}, topic.Entries)
	})

	t.Run("parent is optional", func(t *testing.T) {
		topic, err := topics.Parse("go", []byte("---\nname: go\ndescription: Go\nmetadata:\n  type: topic\n---\n\n## Entries\n\n\n- "+appEntry+"\n"))
		require.NoError(t, err)
		assert.Empty(t, topic.Parent)
		assert.Equal(t, []string{appEntry}, topic.Entries)
	})

	t.Run("ignores other body text and sorts entries", func(t *testing.T) {
		body := "---\nname: go\ndescription: Go\nmetadata:\n  type: topic\n---\n\nnotes\n\n## Entries\n\n- " + libEntry + "\n- " + appEntry + "\n\n## Other\n\n- ignored\n"
		topic, err := topics.Parse("go", []byte(body))
		require.NoError(t, err)
		assert.Equal(t, []string{appEntry, libEntry}, topic.Entries)
	})

	t.Run("rejects name mismatch", func(t *testing.T) {
		_, err := topics.Parse("other", []byte(designDoc))
		require.Error(t, err)
	})

	t.Run("rejects wrong type", func(t *testing.T) {
		_, err := topics.Parse("go", []byte("---\nname: go\ndescription: Go\nmetadata:\n  type: feedback\n---\n"))
		require.Error(t, err)
	})

	t.Run("rejects missing frontmatter", func(t *testing.T) {
		_, err := topics.Parse("go", []byte("## Entries\n"))
		require.Error(t, err)
	})

	t.Run("rejects malformed frontmatter", func(t *testing.T) {
		_, err := topics.Parse("go", []byte("---\nname: [\n---\n"))
		require.Error(t, err)
	})

	t.Run("rejects invalid slug", func(t *testing.T) {
		_, err := topics.Parse("Go", []byte(designDoc))
		require.Error(t, err)
	})
}

func TestTopicMarshal(t *testing.T) {
	t.Run("matches the design format", func(t *testing.T) {
		topic := topics.Topic{
			Slug:        "keycloak",
			Description: "Keycloak realms, clients, tokens and the admin API",
			Parent:      "identity",
			Entries:     []string{libEntry, appEntry, appEntry},
		}
		assert.Equal(t, designDoc, string(topic.Marshal()))
	})

	t.Run("omits the parent line when empty", func(t *testing.T) {
		out := string(topics.Topic{Slug: "go", Description: "Go", Entries: []string{appEntry}}.Marshal())
		assert.NotContains(t, out, "Parent:")
		assert.True(t, strings.HasSuffix(out, "\n"))
		assert.False(t, strings.HasSuffix(out, "\n\n"))
	})

	t.Run("round trips the design document", func(t *testing.T) {
		topic, err := topics.Parse("keycloak", []byte(designDoc))
		require.NoError(t, err)
		assert.Equal(t, designDoc, string(topic.Marshal()))
	})

	t.Run("round trips a description needing quotes", func(t *testing.T) {
		original := topics.Topic{Slug: "go", Description: "Go: modules, \"vendoring\" #1", Entries: []string{appEntry}}
		parsed, err := topics.Parse("go", original.Marshal())
		require.NoError(t, err)
		assert.Equal(t, original, parsed)
		assert.Equal(t, original.Marshal(), parsed.Marshal())
	})

	t.Run("round trips a topic with a parent and no entries", func(t *testing.T) {
		original := topics.Topic{Slug: "data", Description: "Data", Parent: "infra"}
		parsed, err := topics.Parse("data", original.Marshal())
		require.NoError(t, err)
		assert.Equal(t, original, parsed)
		assert.Equal(t, original.Marshal(), parsed.Marshal())
	})

	t.Run("round trips a yaml keyword description", func(t *testing.T) {
		original := topics.Topic{Slug: "go", Description: "null", Entries: []string{appEntry}}
		parsed, err := topics.Parse("go", original.Marshal())
		require.NoError(t, err)
		assert.Equal(t, "null", parsed.Description)
	})
}

func TestRoots(t *testing.T) {
	t.Run("lists topics without parent or with a missing parent, sorted", func(t *testing.T) {
		all := map[string]topics.Topic{
			"zeta":     {Slug: "zeta"},
			"alpha":    {Slug: "alpha", Parent: "zeta"},
			"orphan":   {Slug: "orphan", Parent: "gone"},
			"mariadb":  {Slug: "mariadb", Parent: "alpha"},
			"identity": {Slug: "identity"},
		}
		assert.Equal(t, []string{"identity", "orphan", "zeta"}, topics.Roots(all))
	})

	t.Run("empty map gives an empty non-nil slice", func(t *testing.T) {
		roots := topics.Roots(map[string]topics.Topic{})
		assert.NotNil(t, roots)
		assert.Empty(t, roots)
	})
}

func TestLoad(t *testing.T) {
	t.Run("missing topics dir gives empty map", func(t *testing.T) {
		loaded, err := topics.Load(t.TempDir())
		require.NoError(t, err)
		assert.Empty(t, loaded)
	})

	t.Run("loads topics keyed by slug and skips other files", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "topics/keycloak.md", designDoc)
		writeFile(t, dir, "topics/notes.txt", "x")
		loaded, err := topics.Load(dir)
		require.NoError(t, err)
		require.Len(t, loaded, 1)
		assert.Equal(t, "identity", loaded["keycloak"].Parent)
	})

	t.Run("unparsable file is an error with the path", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "topics/bad.md", "no frontmatter")
		_, err := topics.Load(dir)
		require.Error(t, err)
		var paths []string
		for _, attr := range domain.ErrorAttrs(err) {
			if attr.Key == "path" {
				paths = append(paths, attr.Value.String())
			}
		}
		assert.Equal(t, []string{"topics/bad.md"}, paths)
	})

	t.Run("missing work dir is an error", func(t *testing.T) {
		_, err := topics.Load(filepath.Join(t.TempDir(), "absent"))
		require.Error(t, err)
	})
}
