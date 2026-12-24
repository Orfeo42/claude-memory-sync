package storelinks

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/layout"
)

const (
	alpha = "alpha-project"
	beta  = "beta-project"
)

func workTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		full := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o700))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
	}
	return dir
}

func assertFile(t *testing.T, dir, name, want string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, name))
	require.NoError(t, err)
	assert.Equal(t, want, string(got))
}

func TestNames(t *testing.T) {
	t.Run("stem only without frontmatter", func(t *testing.T) {
		assert.Equal(t, []string{"a"}, Names("a.md", []byte("body\n")))
	})

	t.Run("stem and differing frontmatter name", func(t *testing.T) {
		assert.Equal(t, []string{"a", "long-a"}, Names("a.md", []byte("---\nname: long-a\n---\nbody\n")))
	})

	t.Run("equal frontmatter name is not repeated", func(t *testing.T) {
		assert.Equal(t, []string{"a"}, Names("a.md", []byte("---\nname: a\n---\nbody\n")))
	})

	t.Run("unparseable frontmatter keeps the stem", func(t *testing.T) {
		assert.Equal(t, []string{"a"}, Names("a.md", []byte("---\nname: [\n---\nbody\n")))
	})
}

func TestFollow(t *testing.T) {
	t.Run("note to rule", func(t *testing.T) {
		dir := workTree(t, map[string]string{
			layout.Note(alpha, "b.md"): "see [[a]]\n",
			layout.Rule("style.md"):    "rule\n",
		})

		changed, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}, Target: layout.Rule("style.md")}})

		require.NoError(t, err)
		assert.Equal(t, []string{layout.Note(alpha, "b.md")}, changed)
		assertFile(t, dir, layout.Note(alpha, "b.md"), "see [[style]]\n")
	})

	t.Run("note to skill", func(t *testing.T) {
		dir := workTree(t, map[string]string{
			layout.Note(alpha, "b.md"): "see [[a]]\n",
			layout.Skill("deploy"):     "skill\n",
		})

		_, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}, Target: layout.Skill("deploy")}})

		require.NoError(t, err)
		assertFile(t, dir, layout.Note(alpha, "b.md"), "see [[deploy]]\n")
	})

	t.Run("note to note in the same project", func(t *testing.T) {
		dir := workTree(t, map[string]string{
			layout.Note(alpha, "b.md"): "see [[a]]\n",
			layout.Note(alpha, "c.md"): "kept\n",
		})

		_, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}, Target: layout.Note(alpha, "c.md")}})

		require.NoError(t, err)
		assertFile(t, dir, layout.Note(alpha, "b.md"), "see [[c]]\n")
	})

	t.Run("link from another project", func(t *testing.T) {
		dir := workTree(t, map[string]string{
			layout.Note(beta, "b.md"): "see [[a]]\n",
			layout.Rule("style.md"):   "rule\n",
		})

		changed, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}, Target: layout.Rule("style.md")}})

		require.NoError(t, err)
		assert.Equal(t, []string{layout.Note(beta, "b.md")}, changed)
		assertFile(t, dir, layout.Note(beta, "b.md"), "see [[style]]\n")
	})

	t.Run("link in a rule to the removed note", func(t *testing.T) {
		dir := workTree(t, map[string]string{layout.Rule("style.md"): "see [[a]]\n"})

		_, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}}})

		require.NoError(t, err)
		assertFile(t, dir, layout.Rule("style.md"), "see a\n")
	})

	t.Run("link in a skill to the removed note", func(t *testing.T) {
		dir := workTree(t, map[string]string{layout.Skill("deploy"): "see [[a]]\n"})

		_, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}}})

		require.NoError(t, err)
		assertFile(t, dir, layout.Skill("deploy"), "see a\n")
	})

	t.Run("links in instructions and agents", func(t *testing.T) {
		dir := workTree(t, map[string]string{
			layout.Instructions():   "see [[a]]\n",
			layout.Agent("help.md"): "see [[a]]\n",
		})

		changed, err := Follow(dir, []Replacement{{Names: []string{"a"}}})

		require.NoError(t, err)
		assert.Equal(t, []string{layout.Agent("help.md"), layout.Instructions()}, changed)
	})

	t.Run("same name still live in own project", func(t *testing.T) {
		dir := workTree(t, map[string]string{
			layout.Note(alpha, "b.md"): "see [[a]]\n",
			layout.Note(alpha, "c.md"): "---\nname: a\n---\nkept\n",
		})

		changed, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}}})

		require.NoError(t, err)
		assert.Empty(t, changed)
		assertFile(t, dir, layout.Note(alpha, "b.md"), "see [[a]]\n")
	})

	t.Run("same name in a third project keeps links from outside the removed project", func(t *testing.T) {
		dir := workTree(t, map[string]string{
			layout.Rule("style.md"):   "see [[a]]\n",
			layout.Note(beta, "a.md"): "other\n",
		})

		changed, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}}})

		require.NoError(t, err)
		assert.Empty(t, changed)
		assertFile(t, dir, layout.Rule("style.md"), "see [[a]]\n")
	})

	t.Run("same name in a third project does not keep links inside the removed project", func(t *testing.T) {
		dir := workTree(t, map[string]string{
			layout.Note(alpha, "b.md"): "see [[a]]\n",
			layout.Note(beta, "a.md"):  "other\n",
		})

		changed, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}}})

		require.NoError(t, err)
		assert.Equal(t, []string{layout.Note(alpha, "b.md")}, changed)
		assertFile(t, dir, layout.Note(alpha, "b.md"), "see a\n")
	})

	t.Run("global removed skill replaced by another skill", func(t *testing.T) {
		dir := workTree(t, map[string]string{
			layout.Note(alpha, "b.md"): "use [[old-skill]]\n",
			layout.Skill("new-skill"):  "skill\n",
		})

		_, err := Follow(dir, []Replacement{{Names: []string{"old-skill"}, Target: layout.Skill("new-skill")}})

		require.NoError(t, err)
		assertFile(t, dir, layout.Note(alpha, "b.md"), "use [[new-skill]]\n")
	})

	t.Run("no replacements reads nothing", func(t *testing.T) {
		changed, err := Follow(filepath.Join(t.TempDir(), "missing"), nil)

		require.NoError(t, err)
		assert.Nil(t, changed)
	})

	t.Run("missing work tree fails", func(t *testing.T) {
		_, err := Follow(filepath.Join(t.TempDir(), "missing"), []Replacement{{Names: []string{"a"}}})

		require.ErrorIs(t, err, os.ErrNotExist)
	})

	t.Run("missing knowledge directory", func(t *testing.T) {
		changed, err := Follow(t.TempDir(), []Replacement{{Names: []string{"a"}}})

		require.NoError(t, err)
		assert.Empty(t, changed)
	})

	t.Run("self link becomes visible text", func(t *testing.T) {
		dir := workTree(t, map[string]string{layout.Note(alpha, "c.md"): "see [[a]]\n"})

		_, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}, Target: layout.Note(alpha, "c.md")}})

		require.NoError(t, err)
		assertFile(t, dir, layout.Note(alpha, "c.md"), "see a\n")
	})

	t.Run("missing target leaves the link", func(t *testing.T) {
		dir := workTree(t, map[string]string{layout.Note(alpha, "b.md"): "see [[a]]\n"})

		changed, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}, Target: layout.Rule("gone.md")}})

		require.NoError(t, err)
		assert.Empty(t, changed)
		assertFile(t, dir, layout.Note(alpha, "b.md"), "see [[a]]\n")
	})

	t.Run("shadowed target stem falls back to the name", func(t *testing.T) {
		dir := workTree(t, map[string]string{
			layout.Note(alpha, "b.md"):     "see [[a]]\n",
			layout.Note(alpha, "style.md"): "shadow\n",
			layout.Rule("style.md"):        "---\nname: shared\n---\nrule\n",
		})

		_, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}, Target: layout.Rule("style.md")}})

		require.NoError(t, err)
		assertFile(t, dir, layout.Note(alpha, "b.md"), "see [[shared]]\n")
	})

	t.Run("fully shadowed target leaves the link", func(t *testing.T) {
		dir := workTree(t, map[string]string{
			layout.Note(alpha, "b.md"):     "see [[a]]\n",
			layout.Note(alpha, "style.md"): "shadow\n",
			layout.Rule("style.md"):        "rule\n",
		})

		changed, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}, Target: layout.Rule("style.md")}})

		require.NoError(t, err)
		assert.Empty(t, changed)
		assertFile(t, dir, layout.Note(alpha, "b.md"), "see [[a]]\n")
	})

	t.Run("the file stem is preferred over the name", func(t *testing.T) {
		dir := workTree(t, map[string]string{
			layout.Note(alpha, "b.md"): "see [[a]]\n",
			layout.Rule("style.md"):    "---\nname: house-style\n---\nrule\n",
		})

		_, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}, Target: layout.Rule("style.md")}})

		require.NoError(t, err)
		assertFile(t, dir, layout.Note(alpha, "b.md"), "see [[style]]\n")
	})

	t.Run("a name that cannot be written in a link is not used", func(t *testing.T) {
		dir := workTree(t, map[string]string{
			layout.Note(alpha, "b.md"): "see [[a]]\n",
			layout.Rule("style.md"):    "---\nname: \"Style [v2] | house\"\n---\nrule\n",
		})

		_, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}, Target: layout.Rule("style.md")}})

		require.NoError(t, err)
		assertFile(t, dir, layout.Note(alpha, "b.md"), "see [[style]]\n")
	})

	t.Run("label and anchor are kept", func(t *testing.T) {
		dir := workTree(t, map[string]string{
			layout.Note(alpha, "b.md"): "see [[a#Setup|the setup]]\n",
			layout.Rule("style.md"):    "rule\n",
		})

		_, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}, Target: layout.Rule("style.md")}})

		require.NoError(t, err)
		assertFile(t, dir, layout.Note(alpha, "b.md"), "see [[style#Setup|the setup]]\n")
	})

	t.Run("code spans and fences are untouched", func(t *testing.T) {
		dir := workTree(t, map[string]string{
			layout.Note(alpha, "b.md"): "`[[a]]`\n```\n[[a]]\n```\n[[a]]\n",
		})

		_, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}}})

		require.NoError(t, err)
		assertFile(t, dir, layout.Note(alpha, "b.md"), "`[[a]]`\n```\n[[a]]\n```\na\n")
	})

	t.Run("frontmatter bytes are kept", func(t *testing.T) {
		front := "---\nname:   b\ndescription: \"about [[a]]\"\n---\n"
		dir := workTree(t, map[string]string{layout.Note(alpha, "b.md"): front + "see [[a]]\n"})

		_, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}}})

		require.NoError(t, err)
		assertFile(t, dir, layout.Note(alpha, "b.md"), front+"see a\n")
	})

	t.Run("unparseable frontmatter is kept and the body rewritten", func(t *testing.T) {
		front := "---\nname: [\n---\n"
		dir := workTree(t, map[string]string{layout.Note(alpha, "b.md"): front + "see [[a]]\n"})

		_, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}}})

		require.NoError(t, err)
		assertFile(t, dir, layout.Note(alpha, "b.md"), front+"see a\n")
	})

	t.Run("topics archive skill files and plain files are untouched", func(t *testing.T) {
		untouched := []string{
			layout.Topic("deploy"),
			layout.TopicsIndex(),
			layout.ArchivedNote(alpha, "old.md"),
			layout.SkillFile("deploy", "extra.md"),
			layout.PlainFile("docs", "x.md"),
		}
		files := map[string]string{}
		for _, name := range untouched {
			files[name] = "see [[a]]\n"
		}
		dir := workTree(t, files)

		changed, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a"}}})

		require.NoError(t, err)
		assert.Empty(t, changed)
		assertFile(t, dir, layout.Topic("deploy"), "see [[a]]\n")
		assertFile(t, dir, layout.ArchivedNote(alpha, "old.md"), "see [[a]]\n")
	})

	t.Run("links by stem and by frontmatter name", func(t *testing.T) {
		dir := workTree(t, map[string]string{
			layout.Note(alpha, "b.md"): "[[a]] and [[long-a]]\n",
			layout.Note(alpha, "c.md"): "---\nname: long-c\n---\nkept\n",
		})

		_, err := Follow(dir, []Replacement{{Project: alpha, Names: []string{"a", "long-a"}, Target: layout.Note(alpha, "c.md")}})

		require.NoError(t, err)
		assertFile(t, dir, layout.Note(alpha, "b.md"), "[[c]] and [[c]]\n")
	})

	t.Run("returned paths are sorted and unique", func(t *testing.T) {
		dir := workTree(t, map[string]string{
			layout.Rule("z.md"):        "[[a]] [[d]]\n",
			layout.Note(beta, "b.md"):  "[[a]] [[d]]\n",
			layout.Note(alpha, "b.md"): "[[a]] [[d]]\n",
		})

		changed, err := Follow(dir, []Replacement{{Names: []string{"a"}}, {Names: []string{"d"}}})

		require.NoError(t, err)
		assert.Equal(t, []string{layout.Note(alpha, "b.md"), layout.Note(beta, "b.md"), layout.Rule("z.md")}, changed)
		assertFile(t, dir, layout.Rule("z.md"), "a d\n")
	})
}
