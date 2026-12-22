package topics_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/topics"
)

func seed(t *testing.T, dir string, slug, parent string, entries ...string) {
	t.Helper()
	saveTopic(t, dir, topics.Topic{Slug: slug, Description: "Desc " + slug, Parent: parent, Entries: entries})
}

func TestApplyTopic(t *testing.T) {
	t.Run("creates a topic that gets linked", func(t *testing.T) {
		dir := workTree(t)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{
			{Kind: topics.OpTopic, Slug: "keycloak", Description: "Keycloak admin"},
			{Kind: topics.OpLink, Entry: "keycloak-init.md", Slug: "keycloak"},
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"keycloak"}, result.Created)
		assert.Equal(t, 1, result.Linked)
		assert.Equal(t, []string{layout.TopicsIndex(), layout.Topic("keycloak")}, result.Paths)
		assert.True(t, result.Changed())
		assert.Equal(t, "1 topic link added, 1 topic created", result.Summary())
		assert.Equal(t, []string{appEntry}, mustLoad(t, dir)["keycloak"].Entries)
	})

	t.Run("updates the description of an existing topic", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{{Kind: topics.OpTopic, Slug: "keycloak", Description: "New words"}})
		require.NoError(t, err)
		assert.Empty(t, result.Created)
		assert.Equal(t, "New words", mustLoad(t, dir)["keycloak"].Description)
	})

	t.Run("unchanged state writes nothing", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{{Kind: topics.OpLink, Entry: "keycloak-init.md", Slug: "keycloak"}})
		require.NoError(t, err)
		assert.False(t, result.Changed())
		assert.Empty(t, result.Paths)
		assert.Equal(t, 0, result.Linked)
	})

	t.Run("rejects invalid slug", func(t *testing.T) {
		result, err := topics.Apply(workTree(t), "HOME-dev-app", []topics.Op{{Kind: topics.OpTopic, Slug: "Bad Slug", Description: "x"}})
		require.NoError(t, err)
		assert.Equal(t, []topics.Rejected{{Op: "TOPIC: Bad Slug", Reason: "invalid slug"}}, result.Rejected)
	})

	t.Run("rejects empty description", func(t *testing.T) {
		result, err := topics.Apply(workTree(t), "HOME-dev-app", []topics.Op{{Kind: topics.OpTopic, Slug: "go"}})
		require.NoError(t, err)
		require.Len(t, result.Rejected, 1)
		assert.Equal(t, "invalid description", result.Rejected[0].Reason)
	})

	t.Run("rejects description over 200 chars", func(t *testing.T) {
		result, err := topics.Apply(workTree(t), "HOME-dev-app", []topics.Op{{Kind: topics.OpTopic, Slug: "go", Description: strings.Repeat("a", 201)}})
		require.NoError(t, err)
		assert.Len(t, result.Rejected, 1)
	})

	t.Run("accepts description of exactly 200 chars", func(t *testing.T) {
		result, err := topics.Apply(workTree(t), "HOME-dev-app", []topics.Op{
			{Kind: topics.OpTopic, Slug: "go", Description: strings.Repeat("a", 200)},
			{Kind: topics.OpLink, Entry: "tokens.md", Slug: "go"},
		})
		require.NoError(t, err)
		assert.Empty(t, result.Rejected)
	})

	t.Run("rejects secret in description", func(t *testing.T) {
		result, err := topics.Apply(workTree(t), "HOME-dev-app", []topics.Op{{Kind: topics.OpTopic, Slug: "go", Description: "password: abcdefghijklmnopqrstuvwx"}})
		require.NoError(t, err)
		assert.Len(t, result.Rejected, 1)
	})

	t.Run("rejects hidden characters in description", func(t *testing.T) {
		result, err := topics.Apply(workTree(t), "HOME-dev-app", []topics.Op{{Kind: topics.OpTopic, Slug: "go", Description: "ab" + string(rune(0x202E)) + "cd"}})
		require.NoError(t, err)
		assert.Len(t, result.Rejected, 1)
	})

	t.Run("rejects newline in description", func(t *testing.T) {
		result, err := topics.Apply(workTree(t), "HOME-dev-app", []topics.Op{{Kind: topics.OpTopic, Slug: "go", Description: "a\nb"}})
		require.NoError(t, err)
		assert.Len(t, result.Rejected, 1)
	})

	t.Run("unknown op kind is rejected", func(t *testing.T) {
		result, err := topics.Apply(workTree(t), "HOME-dev-app", []topics.Op{{Kind: "bogus"}})
		require.NoError(t, err)
		assert.Equal(t, []topics.Rejected{{Op: "unknown: bogus", Reason: "unknown operation"}}, result.Rejected)
	})

	t.Run("work dir that does not exist is an error", func(t *testing.T) {
		_, err := topics.Apply(filepath.Join(t.TempDir(), "absent"), "HOME-dev-app", nil)
		require.Error(t, err)
	})

	t.Run("unparsable existing topic is an error", func(t *testing.T) {
		dir := workTree(t)
		writeFile(t, dir, layout.Topic("bad"), "junk")
		_, err := topics.Apply(dir, "HOME-dev-app", nil)
		require.Error(t, err)
	})
}

func TestApplyLink(t *testing.T) {
	t.Run("link twice counts once", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", libEntry)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{
			{Kind: topics.OpLink, Entry: "keycloak-init.md", Slug: "keycloak"},
			{Kind: topics.OpLink, Entry: "keycloak-init.md", Slug: "keycloak"},
		})
		require.NoError(t, err)
		assert.Equal(t, 1, result.Linked)
		assert.Empty(t, result.Rejected)
		assert.Equal(t, []string{appEntry, libEntry}, mustLoad(t, dir)["keycloak"].Entries)
	})

	t.Run("rejects empty project", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", libEntry)
		result, err := topics.Apply(dir, "", []topics.Op{{Kind: topics.OpLink, Entry: "keycloak-init.md", Slug: "keycloak"}})
		require.NoError(t, err)
		assert.Equal(t, []topics.Rejected{{Op: "LINK: keycloak-init.md => keycloak", Reason: "no project"}}, result.Rejected)
	})

	t.Run("rejects bad entry names", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", libEntry)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{
			{Kind: topics.OpLink, Entry: "notes.txt", Slug: "keycloak"},
			{Kind: topics.OpLink, Entry: "../" + layout.Note("HOME-dev-lib", "audience.md"), Slug: "keycloak"},
			{Kind: topics.OpLink, Entry: "sub/x.md", Slug: "keycloak"},
		})
		require.NoError(t, err)
		require.Len(t, result.Rejected, 3)
		for _, rejected := range result.Rejected {
			assert.Equal(t, "invalid entry name", rejected.Reason)
		}
	})

	t.Run("rejects missing entry file", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", libEntry)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{{Kind: topics.OpLink, Entry: "ghost.md", Slug: "keycloak"}})
		require.NoError(t, err)
		assert.Equal(t, "entry not found", result.Rejected[0].Reason)
	})

	t.Run("rejects unknown topic", func(t *testing.T) {
		result, err := topics.Apply(workTree(t), "HOME-dev-app", []topics.Op{{Kind: topics.OpLink, Entry: "tokens.md", Slug: "nope"}})
		require.NoError(t, err)
		assert.Equal(t, "unknown topic", result.Rejected[0].Reason)
	})
}

func TestApplyUnlink(t *testing.T) {
	t.Run("unlinks a member and keeps the topic when entries remain", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry, libEntry)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{{Kind: topics.OpUnlink, Entry: "keycloak-init.md", Slug: "keycloak"}})
		require.NoError(t, err)
		assert.Equal(t, 1, result.Unlinked)
		assert.Equal(t, []string{libEntry}, mustLoad(t, dir)["keycloak"].Entries)
	})

	t.Run("non member is a no-op", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", libEntry)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{{Kind: topics.OpUnlink, Entry: "tokens.md", Slug: "keycloak"}})
		require.NoError(t, err)
		assert.Equal(t, 0, result.Unlinked)
		assert.Empty(t, result.Rejected)
		assert.False(t, result.Changed())
	})

	t.Run("rejects unknown topic and missing entry and empty project", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", libEntry)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{
			{Kind: topics.OpUnlink, Entry: "tokens.md", Slug: "nope"},
			{Kind: topics.OpUnlink, Entry: "ghost.md", Slug: "keycloak"},
		})
		require.NoError(t, err)
		require.Len(t, result.Rejected, 2)
		other, err := topics.Apply(dir, "", []topics.Op{{Kind: topics.OpUnlink, Entry: "tokens.md", Slug: "keycloak"}})
		require.NoError(t, err)
		assert.Equal(t, "no project", other.Rejected[0].Reason)
	})
}

func TestApplyEmptyTopicDeletion(t *testing.T) {
	t.Run("emptied topic is deleted and its file removed", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{{Kind: topics.OpUnlink, Entry: "keycloak-init.md", Slug: "keycloak"}})
		require.NoError(t, err)
		assert.Equal(t, []string{"keycloak"}, result.Deleted)
		assert.Equal(t, []string{layout.TopicsIndex(), layout.Topic("keycloak")}, result.Paths)
		_, statErr := os.Stat(filepath.Join(dir, filepath.FromSlash(layout.Topic("keycloak"))))
		assert.True(t, os.IsNotExist(statErr))
	})

	t.Run("emptied topic with a child survives", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appOther)
		seed(t, dir, "tokens", "keycloak", appEntry)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{{Kind: topics.OpUnlink, Entry: "tokens.md", Slug: "keycloak"}})
		require.NoError(t, err)
		assert.Empty(t, result.Deleted)
		loaded := mustLoad(t, dir)
		assert.Empty(t, loaded["keycloak"].Entries)
		assert.Equal(t, "keycloak", loaded["tokens"].Parent)
	})

	t.Run("grouping topic with no entries survives", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "mariadb", "", appEntry)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{
			{Kind: topics.OpTopic, Slug: "data", Description: "Data"},
			{Kind: topics.OpParent, Slug: "mariadb", Parent: "data"},
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"data"}, result.Created)
		assert.Empty(t, result.Deleted)
		loaded := mustLoad(t, dir)
		assert.Empty(t, loaded["data"].Entries)
		assert.Equal(t, "data", loaded["mariadb"].Parent)
	})

	t.Run("deletion cascades up through empty parents", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "root", "")
		seed(t, dir, "identity", "root")
		seed(t, dir, "keycloak", "identity", appEntry)
		seed(t, dir, "other", "root", libEntry)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{{Kind: topics.OpUnlink, Entry: "keycloak-init.md", Slug: "keycloak"}})
		require.NoError(t, err)
		assert.Equal(t, []string{"identity", "keycloak"}, result.Deleted)
		loaded := mustLoad(t, dir)
		assert.Contains(t, loaded, "root")
		assert.Contains(t, loaded, "other")
	})

	t.Run("topic created without entries leaves no trace", func(t *testing.T) {
		dir := workTree(t)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{{Kind: topics.OpTopic, Slug: "go", Description: "Go"}})
		require.NoError(t, err)
		assert.Empty(t, result.Created)
		assert.Empty(t, result.Deleted)
		assert.False(t, result.Changed())
		_, statErr := os.Stat(filepath.Join(dir, filepath.FromSlash(layout.TopicsDir())))
		assert.True(t, os.IsNotExist(statErr))
	})
}

func TestApplyRelink(t *testing.T) {
	t.Run("moves membership between topics", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "auth", "", appEntry, appOther)
		seed(t, dir, "keycloak", "", libEntry)
		result, err := topics.Apply(dir, "", []topics.Op{{Kind: topics.OpRelink, Entry: appEntry, From: []string{"auth"}, Slug: "keycloak"}})
		require.NoError(t, err)
		assert.Equal(t, 1, result.Linked)
		assert.Equal(t, 1, result.Unlinked)
		loaded := mustLoad(t, dir)
		assert.Equal(t, []string{appOther}, loaded["auth"].Entries)
		assert.Equal(t, []string{appEntry, libEntry}, loaded["keycloak"].Entries)
	})

	t.Run("rejects invalid entry paths", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "auth", "", appEntry)
		seed(t, dir, "keycloak", "", libEntry)
		result, err := topics.Apply(dir, "", []topics.Op{
			{Kind: topics.OpRelink, Entry: "keycloak-init.md", From: []string{"auth"}, Slug: "keycloak"},
		})
		require.NoError(t, err)
		require.Len(t, result.Rejected, 1)
		assert.Equal(t, "invalid entry path", result.Rejected[0].Reason)
	})

	t.Run("rejects missing entry file", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "auth", "", appEntry)
		seed(t, dir, "keycloak", "", libEntry)
		result, err := topics.Apply(dir, "", []topics.Op{{Kind: topics.OpRelink, Entry: layout.Note("HOME-dev-app", "ghost.md"), From: []string{"auth"}, Slug: "keycloak"}})
		require.NoError(t, err)
		assert.Equal(t, "entry not found", result.Rejected[0].Reason)
	})

	t.Run("rejects unknown source or destination", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "auth", "", appEntry)
		result, err := topics.Apply(dir, "", []topics.Op{
			{Kind: topics.OpRelink, Entry: appEntry, From: []string{"nope"}, Slug: "auth"},
			{Kind: topics.OpRelink, Entry: appEntry, From: []string{"auth"}, Slug: "nope"},
			{Kind: topics.OpRelink, Entry: appEntry, Slug: "auth"},
		})
		require.NoError(t, err)
		require.Len(t, result.Rejected, 3)
		assert.Equal(t, "RELINK: "+appEntry+" : nope => auth", result.Rejected[0].Op)
	})

	t.Run("rejects source that does not contain the entry", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "auth", "", appOther)
		seed(t, dir, "keycloak", "", libEntry)
		result, err := topics.Apply(dir, "", []topics.Op{{Kind: topics.OpRelink, Entry: appEntry, From: []string{"auth"}, Slug: "keycloak"}})
		require.NoError(t, err)
		assert.Equal(t, "entry not in source topic", result.Rejected[0].Reason)
	})

	t.Run("rejects same source and destination", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "auth", "", appEntry)
		result, err := topics.Apply(dir, "", []topics.Op{{Kind: topics.OpRelink, Entry: appEntry, From: []string{"auth"}, Slug: "auth"}})
		require.NoError(t, err)
		assert.Equal(t, "topics are the same", result.Rejected[0].Reason)
	})
}

func TestApplyMerge(t *testing.T) {
	t.Run("moves members, reparents children and deletes merged topics", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		seed(t, dir, "auth", "", appEntry, libEntry)
		seed(t, dir, "tokens", "auth", appOther)
		result, err := topics.Apply(dir, "", []topics.Op{{Kind: topics.OpMerge, Slug: "keycloak", From: []string{"auth"}}})
		require.NoError(t, err)
		assert.Equal(t, []string{"auth"}, result.Merged)
		assert.Equal(t, []string{layout.TopicsIndex(), layout.Topic("auth"), layout.Topic("keycloak"), layout.Topic("tokens")}, result.Paths)
		loaded := mustLoad(t, dir)
		assert.NotContains(t, loaded, "auth")
		assert.Equal(t, []string{appEntry, libEntry}, loaded["keycloak"].Entries)
		assert.Equal(t, "keycloak", loaded["tokens"].Parent)
	})

	t.Run("kept topic whose parent is merged loses the parent", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "auth", appEntry)
		seed(t, dir, "auth", "", libEntry)
		_, err := topics.Apply(dir, "", []topics.Op{{Kind: topics.OpMerge, Slug: "keycloak", From: []string{"auth"}}})
		require.NoError(t, err)
		assert.Empty(t, mustLoad(t, dir)["keycloak"].Parent)
	})

	t.Run("merge that would create a longer cycle drops the kept parent", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "mid", appEntry)
		seed(t, dir, "mid", "auth", appOther)
		seed(t, dir, "auth", "", libEntry)
		_, err := topics.Apply(dir, "", []topics.Op{{Kind: topics.OpMerge, Slug: "keycloak", From: []string{"auth"}}})
		require.NoError(t, err)
		loaded := mustLoad(t, dir)
		assert.Equal(t, "keycloak", loaded["mid"].Parent)
		assert.Empty(t, loaded["keycloak"].Parent)
	})

	t.Run("rejects unknown kept topic, unknown source, same topic and no sources", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		result, err := topics.Apply(dir, "", []topics.Op{
			{Kind: topics.OpMerge, Slug: "nope", From: []string{"keycloak"}},
			{Kind: topics.OpMerge, Slug: "keycloak", From: []string{"nope"}},
			{Kind: topics.OpMerge, Slug: "keycloak", From: []string{"keycloak"}},
			{Kind: topics.OpMerge, Slug: "keycloak"},
		})
		require.NoError(t, err)
		require.Len(t, result.Rejected, 4)
		assert.Equal(t, "no merged topics", result.Rejected[3].Reason)
		assert.Empty(t, result.Merged)
	})
}

func TestApplyParent(t *testing.T) {
	t.Run("sets and clears the parent", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		seed(t, dir, "identity", "", libEntry)
		_, err := topics.Apply(dir, "", []topics.Op{{Kind: topics.OpParent, Slug: "keycloak", Parent: "identity"}})
		require.NoError(t, err)
		assert.Equal(t, "identity", mustLoad(t, dir)["keycloak"].Parent)

		_, err = topics.Apply(dir, "", []topics.Op{{Kind: topics.OpParent, Slug: "keycloak"}})
		require.NoError(t, err)
		assert.Empty(t, mustLoad(t, dir)["keycloak"].Parent)
	})

	t.Run("rejects unknown child and unknown parent", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		result, err := topics.Apply(dir, "", []topics.Op{
			{Kind: topics.OpParent, Slug: "nope", Parent: "keycloak"},
			{Kind: topics.OpParent, Slug: "keycloak", Parent: "nope"},
		})
		require.NoError(t, err)
		require.Len(t, result.Rejected, 2)
		assert.Equal(t, "TOPIC-PARENT: keycloak => nope", result.Rejected[1].Op)
	})

	t.Run("rejects self parent", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		result, err := topics.Apply(dir, "", []topics.Op{{Kind: topics.OpParent, Slug: "keycloak", Parent: "keycloak"}})
		require.NoError(t, err)
		assert.Equal(t, "parent would create a cycle", result.Rejected[0].Reason)
	})

	t.Run("rejects an indirect cycle", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "a", "", appEntry)
		seed(t, dir, "b", "a", appOther)
		seed(t, dir, "c", "b", libEntry)
		result, err := topics.Apply(dir, "", []topics.Op{{Kind: topics.OpParent, Slug: "a", Parent: "c"}})
		require.NoError(t, err)
		assert.Equal(t, "parent would create a cycle", result.Rejected[0].Reason)
		assert.Empty(t, mustLoad(t, dir)["a"].Parent)
	})

	t.Run("none renders in the rejection", func(t *testing.T) {
		result, err := topics.Apply(workTree(t), "", []topics.Op{{Kind: topics.OpParent, Slug: "nope"}})
		require.NoError(t, err)
		assert.Equal(t, "TOPIC-PARENT: nope => none", result.Rejected[0].Op)
	})
}

func TestApplyOrder(t *testing.T) {
	t.Run("ops see the evolving state and rejected ops do not stop the rest", func(t *testing.T) {
		dir := workTree(t)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{
			{Kind: topics.OpLink, Entry: "tokens.md", Slug: "go"},
			{Kind: topics.OpTopic, Slug: "go", Description: "Go"},
			{Kind: topics.OpLink, Entry: "tokens.md", Slug: "go"},
		})
		require.NoError(t, err)
		assert.Len(t, result.Rejected, 1)
		assert.Equal(t, 1, result.Linked)
		assert.Equal(t, []string{appOther}, mustLoad(t, dir)["go"].Entries)
	})
}

func TestResultSummary(t *testing.T) {
	t.Run("renders non-zero counts in words", func(t *testing.T) {
		result := topics.Result{Created: []string{"a", "b"}, Merged: []string{"c"}, Linked: 12, Unlinked: 1, Related: 3, Unrelated: 2}
		assert.Equal(t, "12 topic links added, 1 topic link removed, 2 topics created, 1 topic merged, 3 topic relations added, 2 topic relations removed", result.Summary())
	})

	t.Run("uses the singular and the plural of each part", func(t *testing.T) {
		result := topics.Result{Deleted: []string{"a"}, Linked: 2, Related: 1, Unrelated: 1}
		assert.Equal(t, "2 topic links added, 1 topic deleted, 1 topic relation added, 1 topic relation removed", result.Summary())
	})

	t.Run("one added and several removed links are worded by number", func(t *testing.T) {
		result := topics.Result{Linked: 1, Unlinked: 3}

		assert.Equal(t, "1 topic link added, 3 topic links removed", result.Summary())
	})

	t.Run("says the pages changed when nothing is counted", func(t *testing.T) {
		assert.Equal(t, "topic pages updated", topics.Result{}.Summary())
	})
}

func TestResultChanged(t *testing.T) {
	t.Run("false without paths and true with", func(t *testing.T) {
		assert.False(t, topics.Result{}.Changed())
		assert.True(t, topics.Result{Paths: []string{layout.Topic("a")}}.Changed())
	})
}

func TestRepath(t *testing.T) {
	t.Run("replaces the member in every topic", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry, libEntry)
		seed(t, dir, "auth", "", appEntry)
		paths, err := topics.Repath(dir, appEntry, layout.Note("HOME-dev-lib", "moved.md"))
		require.NoError(t, err)
		assert.Equal(t, []string{layout.Topic("auth"), layout.Topic("keycloak")}, paths)
		loaded := mustLoad(t, dir)
		assert.Equal(t, []string{libEntry, layout.Note("HOME-dev-lib", "moved.md")}, loaded["keycloak"].Entries)
		assert.Equal(t, []string{layout.Note("HOME-dev-lib", "moved.md")}, loaded["auth"].Entries)
	})

	t.Run("empty new path deletes an emptied leaf and cascades to its empty parent", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "root", "")
		seed(t, dir, "identity", "root")
		seed(t, dir, "keycloak", "identity", appEntry)
		seed(t, dir, "other", "root", libEntry)
		paths, err := topics.Repath(dir, appEntry, "")
		require.NoError(t, err)
		assert.Equal(t, []string{layout.TopicsIndex(), layout.Topic("identity"), layout.Topic("keycloak"), layout.Topic("root")}, paths)
		loaded := mustLoad(t, dir)
		assert.Contains(t, loaded, "root")
		assert.Contains(t, loaded, "other")
	})

	t.Run("emptied topic with a remaining child survives", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		seed(t, dir, "tokens", "keycloak", appOther)
		paths, err := topics.Repath(dir, appEntry, "")
		require.NoError(t, err)
		assert.Equal(t, []string{layout.Topic("keycloak")}, paths)
		loaded := mustLoad(t, dir)
		assert.Empty(t, loaded["keycloak"].Entries)
		assert.Equal(t, "keycloak", loaded["tokens"].Parent)
	})

	t.Run("collapses duplicates when the new path is already a member", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry, libEntry)
		_, err := topics.Repath(dir, appEntry, libEntry)
		require.NoError(t, err)
		assert.Equal(t, []string{libEntry}, mustLoad(t, dir)["keycloak"].Entries)
	})

	t.Run("no match returns an empty non-nil slice", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", libEntry)
		paths, err := topics.Repath(dir, appEntry, "x")
		require.NoError(t, err)
		assert.NotNil(t, paths)
		assert.Empty(t, paths)
	})

	t.Run("missing topics dir returns an empty slice", func(t *testing.T) {
		paths, err := topics.Repath(t.TempDir(), appEntry, "")
		require.NoError(t, err)
		assert.NotNil(t, paths)
		assert.Empty(t, paths)
	})

	t.Run("missing work dir is an error", func(t *testing.T) {
		_, err := topics.Repath(filepath.Join(t.TempDir(), "absent"), appEntry, "")
		require.Error(t, err)
	})
}

func TestPrune(t *testing.T) {
	t.Run("drops members whose file is gone", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry, layout.Note("HOME-dev-app", "ghost.md"))
		paths, err := topics.Prune(dir)
		require.NoError(t, err)
		assert.Equal(t, []string{layout.Topic("keycloak")}, paths)
		assert.Equal(t, []string{appEntry}, mustLoad(t, dir)["keycloak"].Entries)
	})

	t.Run("deletes a leaf left empty and cascades to its empty parent", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "root", "")
		seed(t, dir, "identity", "root")
		seed(t, dir, "keycloak", "identity", layout.Note("HOME-dev-app", "ghost.md"))
		seed(t, dir, "other", "root", libEntry)
		paths, err := topics.Prune(dir)
		require.NoError(t, err)
		assert.Equal(t, []string{layout.TopicsIndex(), layout.Topic("identity"), layout.Topic("keycloak"), layout.Topic("root")}, paths)
		loaded := mustLoad(t, dir)
		assert.Contains(t, loaded, "root")
		assert.Contains(t, loaded, "other")
	})

	t.Run("keeps an empty grouping topic that still has a child", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "identity", "")
		seed(t, dir, "keycloak", "identity", appOther)
		paths, err := topics.Prune(dir)
		require.NoError(t, err)
		assert.Empty(t, paths)
		assert.Contains(t, mustLoad(t, dir), "identity")
	})

	t.Run("ignores entries escaping the work tree", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry, "../outside.md")
		_, err := topics.Prune(dir)
		require.NoError(t, err)
		assert.Equal(t, []string{appEntry}, mustLoad(t, dir)["keycloak"].Entries)
	})

	t.Run("nothing to prune returns an empty non-nil slice", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		paths, err := topics.Prune(dir)
		require.NoError(t, err)
		assert.NotNil(t, paths)
		assert.Empty(t, paths)
	})

	t.Run("missing topics dir returns an empty slice", func(t *testing.T) {
		paths, err := topics.Prune(t.TempDir())
		require.NoError(t, err)
		assert.NotNil(t, paths)
		assert.Empty(t, paths)
	})
}
