package topics_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/topics"
)

const (
	oldFormat = "---\nname: keycloak\ndescription: Keycloak\nmetadata:\n  type: topic\n---\n\nParent: [[identity]]\n\n## Entries\n\n- " + libEntry + "\n- " + appEntry + "\n"
	noteDoc   = "---\nname: init\ndescription: init timeout\nmetadata:\n  type: project\n---\n\nbody\n"
)

func relateOp(first, second, reason string) topics.Op {
	return topics.Op{Kind: topics.OpRelate, Slug: first, From: []string{second}, Reason: reason}
}

func unrelateOp(first, second string) topics.Op {
	return topics.Op{Kind: topics.OpUnrelate, Slug: first, From: []string{second}}
}

func TestStoreWriteOut(t *testing.T) {
	t.Run("rewrites the parent page when a child description changes", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "identity", "", appOther)
		seed(t, dir, "keycloak", "identity", appEntry)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{{Kind: topics.OpTopic, Slug: "keycloak", Description: "New words"}})
		require.NoError(t, err)
		assert.Equal(t, []string{"topics/INDEX.md", "topics/identity.md", "topics/keycloak.md"}, result.Paths)
		assert.Contains(t, readFile(t, dir, "topics/identity.md"), "- [[keycloak]]: New words\n")
	})

	t.Run("notes carry the description of the note frontmatter", func(t *testing.T) {
		dir := workTree(t)
		writeFile(t, dir, appEntry, noteDoc)
		_, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{
			{Kind: topics.OpTopic, Slug: "keycloak", Description: "Keycloak"},
			{Kind: topics.OpLink, Entry: "keycloak-init.md", Slug: "keycloak"},
			{Kind: topics.OpLink, Entry: "tokens.md", Slug: "keycloak"},
		})
		require.NoError(t, err)
		page := readFile(t, dir, "topics/keycloak.md")
		assert.Contains(t, page, "- [["+appEntry+"]]: init timeout\n")
		assert.Contains(t, page, "- [["+appOther+"]]\n")
	})

	t.Run("writes the index and removes it when no topic is left", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		assert.Equal(t, "# Topics\n\n- keycloak: Desc keycloak\n", readFile(t, dir, "topics/INDEX.md"))
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{{Kind: topics.OpUnlink, Entry: "keycloak-init.md", Slug: "keycloak"}})
		require.NoError(t, err)
		assert.Equal(t, []string{"topics/INDEX.md", "topics/keycloak.md"}, result.Paths)
		_, statErr := os.Stat(filepath.Join(dir, "topics", "INDEX.md"))
		assert.True(t, os.IsNotExist(statErr))
	})
}

func TestRebuild(t *testing.T) {
	t.Run("converts an old format file and writes the index", func(t *testing.T) {
		dir := workTree(t)
		writeFile(t, dir, "topics/keycloak.md", oldFormat)
		writeFile(t, dir, "topics/identity.md", "---\nname: identity\ndescription: Identity\nmetadata:\n  type: topic\n---\n\n## Entries\n\n- "+appOther+"\n")
		paths, err := topics.Rebuild(dir)
		require.NoError(t, err)
		assert.Equal(t, []string{"topics/INDEX.md", "topics/identity.md", "topics/keycloak.md"}, paths)
		page := readFile(t, dir, "topics/keycloak.md")
		assert.Contains(t, page, "## Notes\n\n- [["+appEntry+"]]\n- [["+libEntry+"]]\n")
		assert.NotContains(t, page, "## Entries")
		assert.Contains(t, readFile(t, dir, "topics/identity.md"), "## Sub-topics\n\n- [[keycloak]]: Keycloak\n")
	})

	t.Run("a second run writes nothing", func(t *testing.T) {
		dir := workTree(t)
		writeFile(t, dir, "topics/keycloak.md", oldFormat)
		_, err := topics.Rebuild(dir)
		require.NoError(t, err)
		paths, err := topics.Rebuild(dir)
		require.NoError(t, err)
		assert.NotNil(t, paths)
		assert.Empty(t, paths)
	})

	t.Run("missing topics dir returns an empty slice", func(t *testing.T) {
		paths, err := topics.Rebuild(t.TempDir())
		require.NoError(t, err)
		assert.NotNil(t, paths)
		assert.Empty(t, paths)
	})

	t.Run("missing work dir is an error", func(t *testing.T) {
		_, err := topics.Rebuild(filepath.Join(t.TempDir(), "absent"))
		require.Error(t, err)
	})
}

func TestApplyRelate(t *testing.T) {
	t.Run("stores the relation on both topics", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		seed(t, dir, "terraform", "", libEntry)
		result, err := topics.Apply(dir, "", []topics.Op{relateOp("keycloak", "terraform", "realms are Terraform resources")})
		require.NoError(t, err)
		assert.Equal(t, 1, result.Related)
		assert.Equal(t, []string{"topics/keycloak.md", "topics/terraform.md"}, result.Paths)
		loaded := mustLoad(t, dir)
		assert.Equal(t, []topics.Relation{{Slug: "terraform", Reason: "realms are Terraform resources"}}, loaded["keycloak"].Related)
		assert.Equal(t, []topics.Relation{{Slug: "keycloak", Reason: "realms are Terraform resources"}}, loaded["terraform"].Related)
	})

	t.Run("replaces an existing relation and counts only a change", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		seed(t, dir, "terraform", "", libEntry)
		_, err := topics.Apply(dir, "", []topics.Op{relateOp("keycloak", "terraform", "first")})
		require.NoError(t, err)
		same, err := topics.Apply(dir, "", []topics.Op{relateOp("terraform", "keycloak", "first")})
		require.NoError(t, err)
		assert.Equal(t, 0, same.Related)
		assert.False(t, same.Changed())
		replaced, err := topics.Apply(dir, "", []topics.Op{relateOp("terraform", "keycloak", "second")})
		require.NoError(t, err)
		assert.Equal(t, 1, replaced.Related)
		loaded := mustLoad(t, dir)
		assert.Equal(t, []topics.Relation{{Slug: "terraform", Reason: "second"}}, loaded["keycloak"].Related)
	})

	t.Run("rejects unknown and identical topics", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		result, err := topics.Apply(dir, "", []topics.Op{
			relateOp("keycloak", "nope", "why"),
			relateOp("keycloak", "keycloak", "why"),
			{Kind: topics.OpRelate, Slug: "keycloak", Reason: "why"},
		})
		require.NoError(t, err)
		require.Len(t, result.Rejected, 3)
		assert.Equal(t, "unknown topic", result.Rejected[0].Reason)
		assert.Equal(t, "topics are the same", result.Rejected[1].Reason)
		assert.Equal(t, "unknown topic", result.Rejected[2].Reason)
		assert.Equal(t, 0, result.Related)
	})

	t.Run("rejects an empty, multi line, long or secret reason", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		seed(t, dir, "terraform", "", libEntry)
		long := make([]byte, 201)
		for i := range long {
			long[i] = 'a'
		}
		result, err := topics.Apply(dir, "", []topics.Op{
			relateOp("keycloak", "terraform", ""),
			relateOp("keycloak", "terraform", "one\ntwo"),
			relateOp("keycloak", "terraform", string(long)),
			relateOp("keycloak", "terraform", "token ghp_abcdefghijklmnopqrstuvwxyz0123456789"),
		})
		require.NoError(t, err)
		require.Len(t, result.Rejected, 4)
		for _, rejected := range result.Rejected {
			assert.Equal(t, "invalid relation reason", rejected.Reason)
		}
	})

	t.Run("rejects a relation between a topic and its parent or child", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "identity", "", appOther)
		seed(t, dir, "keycloak", "identity", appEntry)
		result, err := topics.Apply(dir, "", []topics.Op{
			relateOp("keycloak", "identity", "why"),
			relateOp("identity", "keycloak", "why"),
		})
		require.NoError(t, err)
		require.Len(t, result.Rejected, 2)
		assert.Equal(t, "topics already related by the hierarchy", result.Rejected[0].Reason)
		assert.Equal(t, "topics already related by the hierarchy", result.Rejected[1].Reason)
	})
}

func TestApplyUnrelate(t *testing.T) {
	t.Run("removes both sides", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		seed(t, dir, "terraform", "", libEntry)
		_, err := topics.Apply(dir, "", []topics.Op{relateOp("keycloak", "terraform", "why")})
		require.NoError(t, err)
		result, err := topics.Apply(dir, "", []topics.Op{unrelateOp("terraform", "keycloak")})
		require.NoError(t, err)
		assert.Equal(t, 1, result.Unrelated)
		loaded := mustLoad(t, dir)
		assert.Empty(t, loaded["keycloak"].Related)
		assert.Empty(t, loaded["terraform"].Related)
	})

	t.Run("a missing relation is a no-op", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		seed(t, dir, "terraform", "", libEntry)
		result, err := topics.Apply(dir, "", []topics.Op{unrelateOp("terraform", "keycloak")})
		require.NoError(t, err)
		assert.Equal(t, 0, result.Unrelated)
		assert.False(t, result.Changed())
	})

	t.Run("rejects unknown and identical topics", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		result, err := topics.Apply(dir, "", []topics.Op{unrelateOp("keycloak", "nope"), unrelateOp("keycloak", "keycloak")})
		require.NoError(t, err)
		assert.Len(t, result.Rejected, 2)
	})
}

func TestApplyRelationsOnRemoval(t *testing.T) {
	t.Run("deleting a topic drops the relations pointing at it", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		seed(t, dir, "terraform", "", libEntry)
		_, err := topics.Apply(dir, "", []topics.Op{relateOp("keycloak", "terraform", "why")})
		require.NoError(t, err)
		_, err = topics.Apply(dir, "HOME-dev-lib", []topics.Op{{Kind: topics.OpUnlink, Entry: "audience.md", Slug: "terraform"}})
		require.NoError(t, err)
		loaded := mustLoad(t, dir)
		assert.NotContains(t, loaded, "terraform")
		assert.Empty(t, loaded["keycloak"].Related)
	})

	t.Run("merge carries relations and facts to the kept topic", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		seed(t, dir, "auth", "", appOther)
		seed(t, dir, "terraform", "", libEntry)
		seed(t, dir, "oidc", "", "projects/HOME-dev-lib/memory/oidc.md")
		writeFile(t, dir, "projects/HOME-dev-lib/memory/oidc.md", "x\n")
		_, err := topics.Apply(dir, "", []topics.Op{
			relateOp("auth", "terraform", "managed as code"),
			relateOp("auth", "keycloak", "same thing"),
			relateOp("keycloak", "oidc", "keep this one"),
			relateOp("auth", "oidc", "dropped"),
		})
		require.NoError(t, err)
		saveFacts(t, dir, "keycloak", []topics.Fact{{Text: "same", Sources: []string{appEntry}}})
		saveFacts(t, dir, "auth", []topics.Fact{{Text: "same", Sources: []string{appOther}}, {Text: "other", Sources: []string{libEntry}}})

		_, err = topics.Apply(dir, "", []topics.Op{{Kind: topics.OpMerge, Slug: "keycloak", From: []string{"auth"}}})
		require.NoError(t, err)
		loaded := mustLoad(t, dir)
		assert.Equal(t, []topics.Relation{{Slug: "oidc", Reason: "keep this one"}, {Slug: "terraform", Reason: "managed as code"}}, loaded["keycloak"].Related)
		assert.Equal(t, []topics.Relation{{Slug: "keycloak", Reason: "managed as code"}}, loaded["terraform"].Related)
		assert.Equal(t, []topics.Relation{{Slug: "keycloak", Reason: "keep this one"}}, loaded["oidc"].Related)
		assert.Equal(t, []topics.Fact{
			{Text: "same", Sources: []string{appEntry, appOther}},
			{Text: "other", Sources: []string{libEntry}},
		}, loaded["keycloak"].Facts)
	})
}

func saveFacts(t *testing.T, dir, slug string, facts []topics.Fact) {
	t.Helper()
	topic := mustLoad(t, dir)[slug]
	topic.Facts = facts
	saveTopic(t, dir, topic)
}

func TestRepathSources(t *testing.T) {
	t.Run("rewrites the source of a fact", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", appEntry)
		saveFacts(t, dir, "keycloak", []topics.Fact{{Text: "f", Sources: []string{appEntry, libEntry}}})
		paths, err := topics.Repath(dir, appEntry, "archive/moved.md")
		require.NoError(t, err)
		assert.Equal(t, []string{"topics/keycloak.md"}, paths)
		assert.Equal(t, []topics.Fact{{Text: "f", Sources: []string{"archive/moved.md", libEntry}}}, mustLoad(t, dir)["keycloak"].Facts)
	})

	t.Run("an empty new path removes the source and a fact left without sources", func(t *testing.T) {
		dir := workTree(t)
		seed(t, dir, "keycloak", "", libEntry)
		saveFacts(t, dir, "keycloak", []topics.Fact{
			{Text: "kept", Sources: []string{appEntry, libEntry}},
			{Text: "gone", Sources: []string{appEntry}},
		})
		_, err := topics.Repath(dir, appEntry, "")
		require.NoError(t, err)
		assert.Equal(t, []topics.Fact{{Text: "kept", Sources: []string{libEntry}}}, mustLoad(t, dir)["keycloak"].Facts)
	})
}
