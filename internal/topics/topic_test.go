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

	t.Run("parses the page format", func(t *testing.T) {
		topic, err := topics.Parse("keycloak", []byte(pageDoc))
		require.NoError(t, err)
		assert.Equal(t, "identity", topic.Parent)
		assert.Equal(t, []string{appEntry, libEntry}, topic.Entries)
		assert.Equal(t, []topics.Relation{
			{Slug: "openstack", Reason: "Keystone federates logins"},
			{Slug: "terraform", Reason: "realms are Terraform resources"},
		}, topic.Related)
		assert.Equal(t, pageTopic.Facts, topic.Facts)
	})

	t.Run("fact text keeps parentheses and a colon", func(t *testing.T) {
		body := "---\nname: go\ndescription: Go\nmetadata:\n  type: topic\n---\n\n## Facts\n\n- Use x (sources: none) here: ok (sources: [[" + appEntry + "]])\n"
		topic, err := topics.Parse("go", []byte(body))
		require.NoError(t, err)
		assert.Equal(t, []topics.Fact{{Text: "Use x (sources: none) here: ok", Sources: []string{appEntry}}}, topic.Facts)
	})

	t.Run("drops a sourceless fact and a reasonless relation", func(t *testing.T) {
		body := "---\nname: go\ndescription: Go\nmetadata:\n  type: topic\n---\n\n## Related\n\n- [[rust]]\n- [[zig]]:\n\n## Facts\n\n- no source\n- empty (sources: )\n"
		topic, err := topics.Parse("go", []byte(body))
		require.NoError(t, err)
		assert.Empty(t, topic.Related)
		assert.Empty(t, topic.Facts)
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

const pageDoc = `---
name: keycloak
description: Keycloak realms, clients, tokens and the admin API
metadata:
  type: topic
---

Parent: [[identity]]

## Related

- [[openstack]]: Keystone federates logins
- [[terraform]]: realms are Terraform resources

## Facts

- A client needs the role grant and an audience mapper (both): otherwise the token is rejected. (sources: [[` + appEntry + `]], [[` + libEntry + `]])

## Sub-topics

- [[keycloak-orgs]]: Organizations
- [[keycloak-tokens]]

## Notes

- [[` + appEntry + `]]: init timeout
- [[` + libEntry + `]]
`

var pageTopic = topics.Topic{
	Slug:        "keycloak",
	Description: "Keycloak realms, clients, tokens and the admin API",
	Parent:      "identity",
	Related: []topics.Relation{
		{Slug: "terraform", Reason: "realms are Terraform resources"},
		{Slug: "openstack", Reason: "Keystone federates logins"},
		{Slug: "openstack", Reason: "duplicate"},
	},
	Facts: []topics.Fact{{
		Text:    "A client needs the role grant and an audience mapper (both): otherwise the token is rejected.",
		Sources: []string{appEntry, libEntry},
	}},
	Entries: []string{appEntry, libEntry},
}

var pageView = topics.View{
	Children: []topics.Ref{{Target: "keycloak-orgs", Description: "Organizations"}, {Target: "keycloak-tokens"}},
	Notes:    []topics.Ref{{Target: appEntry, Description: "init timeout"}, {Target: libEntry}},
}

func notesOf(topic topics.Topic) []topics.Ref {
	notes := make([]topics.Ref, 0, len(topic.Entries))
	for _, entry := range topic.Entries {
		notes = append(notes, topics.Ref{Target: entry})
	}
	return notes
}

func TestTopicRender(t *testing.T) {
	t.Run("matches the page format with every section", func(t *testing.T) {
		assert.Equal(t, pageDoc, string(pageTopic.Render(pageView)))
	})

	t.Run("omits the parent line and every empty section", func(t *testing.T) {
		out := string(topics.Topic{Slug: "go", Description: "Go"}.Render(topics.View{}))
		assert.Equal(t, "---\nname: go\ndescription: Go\nmetadata:\n  type: topic\n---\n", out)
	})

	t.Run("ends with exactly one newline", func(t *testing.T) {
		out := string(pageTopic.Render(pageView))
		assert.True(t, strings.HasSuffix(out, "\n"))
		assert.False(t, strings.HasSuffix(out, "\n\n"))
	})

	t.Run("drops a sourceless fact and a reasonless relation", func(t *testing.T) {
		out := string(topics.Topic{
			Slug:    "go",
			Related: []topics.Relation{{Slug: "rust"}},
			Facts:   []topics.Fact{{Text: "no source"}},
		}.Render(topics.View{}))
		assert.NotContains(t, out, "## Facts")
		assert.NotContains(t, out, "## Related")
		assert.NotContains(t, out, "no source")
	})

	t.Run("round trips the page", func(t *testing.T) {
		parsed, err := topics.Parse("keycloak", pageTopic.Render(pageView))
		require.NoError(t, err)
		want := pageTopic
		want.Related = []topics.Relation{{Slug: "openstack", Reason: "Keystone federates logins"}, {Slug: "terraform", Reason: "realms are Terraform resources"}}
		assert.Equal(t, want, parsed)
	})

	t.Run("round trips a description needing quotes", func(t *testing.T) {
		original := topics.Topic{Slug: "go", Description: "Go: modules, \"vendoring\" #1", Entries: []string{appEntry}}
		parsed, err := topics.Parse("go", original.Render(topics.View{Notes: notesOf(original)}))
		require.NoError(t, err)
		assert.Equal(t, original, parsed)
	})

	t.Run("round trips a topic with a parent and no entries", func(t *testing.T) {
		original := topics.Topic{Slug: "data", Description: "Data", Parent: "infra"}
		parsed, err := topics.Parse("data", original.Render(topics.View{Notes: notesOf(original)}))
		require.NoError(t, err)
		assert.Equal(t, original, parsed)
	})

	t.Run("round trips a yaml keyword description", func(t *testing.T) {
		original := topics.Topic{Slug: "go", Description: "null", Entries: []string{appEntry}}
		parsed, err := topics.Parse("go", original.Render(topics.View{Notes: notesOf(original)}))
		require.NoError(t, err)
		assert.Equal(t, "null", parsed.Description)
	})
}

func TestIndex(t *testing.T) {
	t.Run("lists the hierarchy in pre-order with indentation", func(t *testing.T) {
		all := map[string]topics.Topic{
			"zeta":      {Slug: "zeta", Description: "Z"},
			"identity":  {Slug: "identity", Description: "Who a user is"},
			"keycloak":  {Slug: "keycloak", Description: "Keycloak", Parent: "identity"},
			"admin-api": {Slug: "admin-api", Parent: "keycloak"},
			"abc":       {Slug: "abc", Description: "ABC", Parent: "identity"},
		}
		want := "# Topics\n\n- identity: Who a user is\n  - abc: ABC\n  - keycloak: Keycloak\n    - admin-api\n- zeta: Z\n"
		assert.Equal(t, want, string(topics.Index(all)))
	})

	t.Run("a topic with a missing parent is a root", func(t *testing.T) {
		all := map[string]topics.Topic{"orphan": {Slug: "orphan", Description: "O", Parent: "gone"}}
		assert.Equal(t, "# Topics\n\n- orphan: O\n", string(topics.Index(all)))
	})

	t.Run("a cycle lists each topic once", func(t *testing.T) {
		all := map[string]topics.Topic{
			"a": {Slug: "a", Description: "A", Parent: "b"},
			"b": {Slug: "b", Description: "B", Parent: "a"},
		}
		assert.Equal(t, "# Topics\n\n- a: A\n  - b: B\n", string(topics.Index(all)))
	})

	t.Run("no topics gives the heading only", func(t *testing.T) {
		assert.Equal(t, "# Topics\n", string(topics.Index(map[string]topics.Topic{})))
	})
}

func TestIndexPath(t *testing.T) {
	t.Run("is under the topics directory", func(t *testing.T) {
		assert.Equal(t, "topics/INDEX.md", topics.IndexPath())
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

	t.Run("skips the index file", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "topics/keycloak.md", designDoc)
		writeFile(t, dir, topics.IndexPath(), "# Topics\n")
		loaded, err := topics.Load(dir)
		require.NoError(t, err)
		assert.Len(t, loaded, 1)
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
