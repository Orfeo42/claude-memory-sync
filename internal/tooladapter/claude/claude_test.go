package claude_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinelayout"
	"claude-memory-sync/internal/tooladapter"
	"claude-memory-sync/internal/tooladapter/claude"
)

func doc(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

func toKnowledgeContent(t *testing.T, path, content string) string {
	t.Helper()
	entries, err := claude.New().ToKnowledge(tooladapter.File{Path: path, Content: []byte(content)})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	return string(entries[0].Content)
}

func fromKnowledgeContent(t *testing.T, path, content string) string {
	t.Helper()
	files, err := claude.New().FromKnowledge([]tooladapter.Entry{{Path: path, Content: []byte(content)}})
	require.NoError(t, err)
	index := slices.IndexFunc(files, func(f tooladapter.File) bool { return !strings.HasSuffix(f.Path, "MEMORY.md") })
	require.GreaterOrEqual(t, index, 0)
	return string(files[index].Content)
}

func TestTool(t *testing.T) {
	t.Run("name is claude", func(t *testing.T) {
		require.Equal(t, "claude", claude.New().Tool())
	})
}

func TestToKnowledge(t *testing.T) {
	t.Run("instructions", func(t *testing.T) {
		entries, err := claude.New().ToKnowledge(tooladapter.File{Path: "global/CLAUDE.md", Content: []byte("# Alpha\n")})
		require.NoError(t, err)
		require.Equal(t, []tooladapter.Entry{{Path: layout.Instructions(), Content: []byte("# Alpha\n")}}, entries)
	})
	t.Run("rule", func(t *testing.T) {
		entries, err := claude.New().ToKnowledge(tooladapter.File{Path: "global/rules/go.md", Content: []byte("body\n")})
		require.NoError(t, err)
		require.Equal(t, []tooladapter.Entry{{Path: layout.Rule("go.md"), Content: []byte("body\n")}}, entries)
	})
	t.Run("skill", func(t *testing.T) {
		entries, err := claude.New().ToKnowledge(tooladapter.File{Path: "global/skills/deploy-checks/SKILL.md", Content: []byte("body\n")})
		require.NoError(t, err)
		require.Equal(t, []tooladapter.Entry{{Path: layout.Skill("deploy-checks"), Content: []byte("body\n")}}, entries)
	})
	t.Run("skill file keeps bytes even with frontmatter shape", func(t *testing.T) {
		content := doc("---", "paths: x", "---", "body")
		entries, err := claude.New().ToKnowledge(tooladapter.File{Path: "global/skills/deploy-checks/scripts/run.sh", Content: []byte(content)})
		require.NoError(t, err)
		require.Equal(t, []tooladapter.Entry{{Path: layout.SkillFile("deploy-checks", "scripts/run.sh"), Content: []byte(content)}}, entries)
	})
	t.Run("skill file directly under skill dir", func(t *testing.T) {
		entries, err := claude.New().ToKnowledge(tooladapter.File{Path: "global/skills/deploy-checks/notes.md", Content: []byte("x")})
		require.NoError(t, err)
		require.Equal(t, layout.SkillFile("deploy-checks", "notes.md"), entries[0].Path)
	})
	t.Run("agent", func(t *testing.T) {
		entries, err := claude.New().ToKnowledge(tooladapter.File{Path: "global/agents/reviewer.md", Content: []byte("body\n")})
		require.NoError(t, err)
		require.Equal(t, []tooladapter.Entry{{Path: layout.Agent("reviewer.md"), Content: []byte("body\n")}}, entries)
	})
	t.Run("note", func(t *testing.T) {
		entries, err := claude.New().ToKnowledge(tooladapter.File{Path: "projects/alpha-project/memory/deploy.md", Content: []byte("body\n")})
		require.NoError(t, err)
		require.Equal(t, []tooladapter.Entry{{Path: layout.Note("alpha-project", "deploy.md"), Content: []byte("body\n")}}, entries)
	})
	t.Run("memory index yields nothing", func(t *testing.T) {
		entries, err := claude.New().ToKnowledge(tooladapter.File{Path: "projects/alpha-project/memory/MEMORY.md", Content: []byte("- x\n")})
		require.NoError(t, err)
		require.Empty(t, entries)
		require.NotNil(t, entries)
	})
	t.Run("topic", func(t *testing.T) {
		entries, err := claude.New().ToKnowledge(tooladapter.File{Path: "topics/release.md", Content: []byte("body\n")})
		require.NoError(t, err)
		require.Equal(t, []tooladapter.Entry{{Path: layout.Topic("release"), Content: []byte("body\n")}}, entries)
	})
	t.Run("topics index", func(t *testing.T) {
		entries, err := claude.New().ToKnowledge(tooladapter.File{Path: "topics/INDEX.md", Content: []byte("- a\n")})
		require.NoError(t, err)
		require.Equal(t, []tooladapter.Entry{{Path: layout.TopicsIndex(), Content: []byte("- a\n")}}, entries)
	})
}

func TestDerivedFile(t *testing.T) {
	t.Run("notes index", func(t *testing.T) {
		indexPath := machinelayout.NotesIndex("alpha-project")
		file, ok := claude.New().DerivedFile(indexPath)
		require.True(t, ok)
		require.Equal(t, indexPath, file.Path)
		require.Equal(t, "# Memory index\n", string(file.Content))
	})
	t.Run("same content as the index derived from a note", func(t *testing.T) {
		indexPath := machinelayout.NotesIndex("alpha-project")
		derived, ok := claude.New().DerivedFile(indexPath)
		require.True(t, ok)
		files, err := claude.New().FromKnowledge([]tooladapter.Entry{{Path: layout.Note("alpha-project", "fact.md"), Content: []byte("fact\n")}})
		require.NoError(t, err)
		require.Contains(t, files, derived)
	})
	t.Run("note", func(t *testing.T) {
		_, ok := claude.New().DerivedFile(machinelayout.Note("alpha-project", "fact.md"))
		require.False(t, ok)
	})
	t.Run("rule", func(t *testing.T) {
		_, ok := claude.New().DerivedFile("global/rules/go.md")
		require.False(t, ok)
	})
	t.Run("malformed path", func(t *testing.T) {
		_, ok := claude.New().DerivedFile("projects//memory/" + machinelayout.NotesIndexName())
		require.False(t, ok)
	})
}

func TestToKnowledgeUnknownPath(t *testing.T) {
	unknown := func(t *testing.T, path string) {
		t.Helper()
		entries, err := claude.New().ToKnowledge(tooladapter.File{Path: path, Content: []byte("x")})
		require.ErrorIs(t, err, tooladapter.ErrUnknownPath)
		require.Nil(t, entries)
	}
	t.Run("empty", func(t *testing.T) { unknown(t, "") })
	t.Run("leading slash", func(t *testing.T) { unknown(t, "/global/CLAUDE.md") })
	t.Run("empty segment", func(t *testing.T) { unknown(t, "global//CLAUDE.md") })
	t.Run("dot segment", func(t *testing.T) { unknown(t, "global/./CLAUDE.md") })
	t.Run("parent segment", func(t *testing.T) { unknown(t, "global/../CLAUDE.md") })
	t.Run("trailing slash", func(t *testing.T) { unknown(t, "global/CLAUDE.md/") })
	t.Run("unknown root", func(t *testing.T) { unknown(t, "settings.json") })
	t.Run("global file", func(t *testing.T) { unknown(t, "global/settings.json") })
	t.Run("rule nested", func(t *testing.T) { unknown(t, "global/rules/sub/go.md") })
	t.Run("rule not markdown", func(t *testing.T) { unknown(t, "global/rules/go.txt") })
	t.Run("agent nested", func(t *testing.T) { unknown(t, "global/agents/sub/reviewer.md") })
	t.Run("skill without file", func(t *testing.T) { unknown(t, "global/skills/deploy-checks") })
	t.Run("skills dir file", func(t *testing.T) { unknown(t, "global/skills/README.md") })
	t.Run("note nested", func(t *testing.T) { unknown(t, "projects/alpha-project/memory/sub/deploy.md") })
	t.Run("note not markdown", func(t *testing.T) { unknown(t, "projects/alpha-project/memory/deploy.txt") })
	t.Run("project other dir", func(t *testing.T) { unknown(t, "projects/alpha-project/sessions/deploy.md") })
	t.Run("project dir only", func(t *testing.T) { unknown(t, "projects/alpha-project") })
	t.Run("topic nested", func(t *testing.T) { unknown(t, "topics/sub/release.md") })
	t.Run("topic not markdown", func(t *testing.T) { unknown(t, "topics/release.txt") })
}

func TestToKnowledgeFrontmatter(t *testing.T) {
	t.Run("tool-only keys move under extra, value with colon stays verbatim", func(t *testing.T) {
		in := doc("---", "name: deploy-checks", "description: Check: things", "allowed-tools: Read, Grep", "---", "body")
		want := doc("---", "name: deploy-checks", "description: Check: things", "extra:", "  claude:", "    allowed-tools: Read, Grep", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, "global/skills/deploy-checks/SKILL.md", in))
	})
	t.Run("no tool-only keys writes no extra", func(t *testing.T) {
		in := doc("---", "name: deploy-checks", "description: x", "---", "body")
		require.Equal(t, in, toKnowledgeContent(t, "global/skills/deploy-checks/SKILL.md", in))
	})
	t.Run("metadata with only type becomes type", func(t *testing.T) {
		in := doc("---", "name: a", "metadata:", "  type: feedback", "---", "body")
		want := doc("---", "name: a", "type: feedback", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, "projects/alpha-project/memory/a.md", in))
	})
	t.Run("metadata with trailing spaces and tab indent", func(t *testing.T) {
		in := doc("---", "metadata:  ", "\ttype:   user", "---", "body")
		want := doc("---", "type: user", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, "projects/alpha-project/memory/a.md", in))
	})
	t.Run("metadata with extra sub-keys keeps the block in extra and yields type", func(t *testing.T) {
		in := doc("---", "name: a", "metadata:", "  type: feedback", "  origin: x", "---", "body")
		want := doc("---", "name: a", "type: feedback", "extra:", "  claude:", "    metadata:", "      type: feedback", "      origin: x", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, "projects/alpha-project/memory/a.md", in))
	})
	t.Run("flow metadata with only type becomes type", func(t *testing.T) {
		in := doc("---", "metadata: {type: user}", "---", "body")
		want := doc("---", "type: user", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, "projects/alpha-project/memory/a.md", in))
	})
	t.Run("top-level type alone stays neutral", func(t *testing.T) {
		in := doc("---", "name: a", "type: project", "---", "body")
		require.Equal(t, in, toKnowledgeContent(t, "projects/alpha-project/memory/a.md", in))
	})
	t.Run("top-level type wins over the metadata type", func(t *testing.T) {
		in := doc("---", "type: project", "metadata:", "  type: feedback", "---", "body")
		want := doc("---", "type: project", "extra:", "  claude:", "    metadata:", "      type: feedback", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, "projects/alpha-project/memory/a.md", in))
	})
	t.Run("rule paths become applies_to inline", func(t *testing.T) {
		in := doc("---", "paths: [\"**/*.go\"]", "---", "body")
		want := doc("---", "applies_to: [\"**/*.go\"]", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, "global/rules/go.md", in))
	})
	t.Run("rule paths list at column zero", func(t *testing.T) {
		in := doc("---", "paths:", "- \"**/*.go\"", "- go.mod", "---", "body")
		want := doc("---", "applies_to:", "- \"**/*.go\"", "- go.mod", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, "global/rules/go.md", in))
	})
	t.Run("rule paths list indented", func(t *testing.T) {
		in := doc("---", "paths:", "  - \"**/*.go\"", "  - go.mod", "---", "body")
		want := doc("---", "applies_to:", "  - \"**/*.go\"", "  - go.mod", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, "global/rules/go.md", in))
	})
	t.Run("paths outside rules is tool-only", func(t *testing.T) {
		in := doc("---", "paths: x", "---", "body")
		want := doc("---", "extra:", "  claude:", "    paths: x", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, "global/agents/reviewer.md", in))
	})
	t.Run("preamble comment stays in place", func(t *testing.T) {
		in := doc("---", "# keep me", "", "name: a", "model: opus", "---", "body")
		want := doc("---", "# keep me", "", "name: a", "extra:", "  claude:", "    model: opus", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, "global/agents/reviewer.md", in))
	})
	t.Run("agent with model and permissionMode, tool-only order kept", func(t *testing.T) {
		in := doc("---", "model: opus", "name: reviewer", "permissionMode: plan", "description: Reviews", "---", "body")
		want := doc("---", "name: reviewer", "description: Reviews", "extra:", "  claude:", "    model: opus", "    permissionMode: plan", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, "global/agents/reviewer.md", in))
	})
	t.Run("continuation lines and empty lines of tool-only items", func(t *testing.T) {
		in := doc("---", "tools:", "  - Read", "", "  - Grep", "name: a", "---", "body")
		want := doc("---", "name: a", "extra:", "  claude:", "    tools:", "      - Read", "", "      - Grep", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, "global/agents/reviewer.md", in))
	})
	t.Run("existing extra nests under claude", func(t *testing.T) {
		in := doc("---", "name: a", "extra:", "  foo: 1", "---", "body")
		want := doc("---", "name: a", "extra:", "  claude:", "    extra:", "      foo: 1", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, "global/agents/reviewer.md", in))
	})
	t.Run("closing delimiter at end of file", func(t *testing.T) {
		in := "---\nname: a\nmodel: x\n---"
		want := "---\nname: a\nextra:\n  claude:\n    model: x\n---"
		require.Equal(t, want, toKnowledgeContent(t, "global/agents/reviewer.md", in))
	})
	t.Run("no frontmatter unchanged", func(t *testing.T) {
		in := doc("# Title", "model: x")
		require.Equal(t, in, toKnowledgeContent(t, "global/agents/reviewer.md", in))
	})
	t.Run("unterminated frontmatter unchanged", func(t *testing.T) {
		in := doc("---", "name: a", "model: x")
		require.Equal(t, in, toKnowledgeContent(t, "global/agents/reviewer.md", in))
	})
	t.Run("crlf unchanged", func(t *testing.T) {
		in := "---\r\nname: a\r\nmodel: x\r\n---\r\nbody\r\n"
		require.Equal(t, in, toKnowledgeContent(t, "global/agents/reviewer.md", in))
	})
	t.Run("empty content unchanged", func(t *testing.T) {
		require.Empty(t, toKnowledgeContent(t, "global/agents/reviewer.md", ""))
	})
	t.Run("instructions keep frontmatter shape untouched", func(t *testing.T) {
		in := doc("---", "model: x", "---", "body")
		require.Equal(t, in, toKnowledgeContent(t, "global/CLAUDE.md", in))
	})
}

func TestToKnowledgeTopicLinks(t *testing.T) {
	t.Run("note links are rewritten", func(t *testing.T) {
		in := "See [[projects/alpha-project/memory/deploy.md]] and [[projects/beta-project/memory/go.md]].\n"
		want := "See [[" + layout.Note("alpha-project", "deploy.md") + "]] and [[" + layout.Note("beta-project", "go.md") + "]].\n"
		require.Equal(t, want, toKnowledgeContent(t, "topics/release.md", in))
	})
	t.Run("other links untouched", func(t *testing.T) {
		in := "[[topics/other.md]] [[projects/alpha-project/memory/MEMORY.md]] [[projects/alpha-project/memory/sub/x.md]] [[plain]] [text](x)\n"
		require.Equal(t, in, toKnowledgeContent(t, "topics/release.md", in))
	})
	t.Run("links inside frontmatter are rewritten too", func(t *testing.T) {
		in := doc("---", "name: [[projects/alpha-project/memory/deploy.md]]", "---", "body")
		want := doc("---", "name: [["+layout.Note("alpha-project", "deploy.md")+"]]", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, "topics/release.md", in))
	})
	t.Run("links outside topics untouched", func(t *testing.T) {
		in := "[[projects/alpha-project/memory/deploy.md]]\n"
		require.Equal(t, in, toKnowledgeContent(t, "projects/alpha-project/memory/a.md", in))
	})
}

func TestFromKnowledge(t *testing.T) {
	t.Run("every kind maps back with derived index and sorted", func(t *testing.T) {
		entries := []tooladapter.Entry{
			{Path: layout.TopicsIndex(), Content: []byte("t\n")},
			{Path: layout.Topic("release"), Content: []byte("t\n")},
			{Path: layout.Note("alpha-project", "deploy.md"), Content: []byte("n\n")},
			{Path: layout.Agent("reviewer.md"), Content: []byte("a\n")},
			{Path: layout.SkillFile("deploy-checks", "scripts/run.sh"), Content: []byte("s\n")},
			{Path: layout.Skill("deploy-checks"), Content: []byte("k\n")},
			{Path: layout.Rule("go.md"), Content: []byte("r\n")},
			{Path: layout.Instructions(), Content: []byte("i\n")},
		}
		files, err := claude.New().FromKnowledge(entries)
		require.NoError(t, err)
		want := []tooladapter.File{
			{Path: "global/CLAUDE.md", Content: []byte("i\n")},
			{Path: "global/agents/reviewer.md", Content: []byte("a\n")},
			{Path: "global/rules/go.md", Content: []byte("r\n")},
			{Path: "global/skills/deploy-checks/SKILL.md", Content: []byte("k\n")},
			{Path: "global/skills/deploy-checks/scripts/run.sh", Content: []byte("s\n")},
			{Path: "projects/alpha-project/memory/MEMORY.md", Content: []byte("# Memory index\n")},
			{Path: "projects/alpha-project/memory/deploy.md", Content: []byte("n\n")},
			{Path: "topics/INDEX.md", Content: []byte("t\n")},
			{Path: "topics/release.md", Content: []byte("t\n")},
		}
		require.Equal(t, want, files)
	})
	t.Run("one index per project", func(t *testing.T) {
		entries := []tooladapter.Entry{
			{Path: layout.Note("beta-project", "a.md"), Content: []byte("a")},
			{Path: layout.Note("alpha-project", "a.md"), Content: []byte("a")},
			{Path: layout.Note("alpha-project", "b.md"), Content: []byte("b")},
		}
		files, err := claude.New().FromKnowledge(entries)
		require.NoError(t, err)
		paths := make([]string, 0, len(files))
		for _, f := range files {
			paths = append(paths, f.Path)
		}
		require.Equal(t, []string{
			"projects/alpha-project/memory/MEMORY.md",
			"projects/alpha-project/memory/a.md",
			"projects/alpha-project/memory/b.md",
			"projects/beta-project/memory/MEMORY.md",
			"projects/beta-project/memory/a.md",
		}, paths)
	})
	t.Run("no notes means no index", func(t *testing.T) {
		files, err := claude.New().FromKnowledge([]tooladapter.Entry{{Path: layout.Rule("go.md"), Content: []byte("r")}})
		require.NoError(t, err)
		require.Len(t, files, 1)
	})
	t.Run("empty input yields empty slice", func(t *testing.T) {
		files, err := claude.New().FromKnowledge(nil)
		require.NoError(t, err)
		require.Empty(t, files)
		require.NotNil(t, files)
	})
	t.Run("other kinds are skipped", func(t *testing.T) {
		entries := []tooladapter.Entry{
			{Path: machinelayout.NotesIndex("alpha-project"), Content: []byte("x")},
			{Path: layout.ArchivedNote("alpha-project", "old.md"), Content: []byte("x")},
			{Path: layout.PlainFile("scratch", "a.txt"), Content: []byte("x")},
			{Path: layout.ListsFile(), Content: []byte("x")},
			{Path: "unknown/place.md", Content: []byte("x")},
		}
		files, err := claude.New().FromKnowledge(entries)
		require.NoError(t, err)
		require.Empty(t, files)
	})
	t.Run("duplicate entry path is malformed", func(t *testing.T) {
		entries := []tooladapter.Entry{
			{Path: layout.Rule("go.md"), Content: []byte("a")},
			{Path: layout.Rule("go.md"), Content: []byte("b")},
		}
		files, err := claude.New().FromKnowledge(entries)
		require.ErrorIs(t, err, tooladapter.ErrMalformed)
		require.Nil(t, files)
	})
	t.Run("duplicate skipped kind is still malformed", func(t *testing.T) {
		entries := []tooladapter.Entry{
			{Path: layout.ListsFile(), Content: []byte("a")},
			{Path: layout.ListsFile(), Content: []byte("b")},
		}
		_, err := claude.New().FromKnowledge(entries)
		require.ErrorIs(t, err, tooladapter.ErrMalformed)
	})
	t.Run("malformed content names the failing entry", func(t *testing.T) {
		in := doc("---", "type: a", "  more", "---", "body")
		_, err := claude.New().FromKnowledge([]tooladapter.Entry{{Path: layout.Note("alpha-project", "a.md"), Content: []byte(in)}})
		require.ErrorIs(t, err, tooladapter.ErrMalformed)
	})
}

func TestFromKnowledgeFrontmatter(t *testing.T) {
	notePath := layout.Note("alpha-project", "a.md")
	t.Run("type becomes metadata block", func(t *testing.T) {
		in := doc("---", "name: a", "type: feedback", "---", "body")
		want := doc("---", "name: a", "metadata:", "  type: feedback", "---", "body")
		require.Equal(t, want, fromKnowledgeContent(t, notePath, in))
	})
	t.Run("type with continuation is malformed", func(t *testing.T) {
		in := doc("---", "type: feedback", "  more", "---", "body")
		_, err := claude.New().FromKnowledge([]tooladapter.Entry{{Path: notePath, Content: []byte(in)}})
		require.ErrorIs(t, err, tooladapter.ErrMalformed)
	})
	t.Run("rule applies_to becomes paths", func(t *testing.T) {
		in := doc("---", "applies_to:", "- \"**/*.go\"", "---", "body")
		want := doc("---", "paths:", "- \"**/*.go\"", "---", "body")
		require.Equal(t, want, fromKnowledgeContent(t, layout.Rule("go.md"), in))
	})
	t.Run("applies_to outside rules stays", func(t *testing.T) {
		in := doc("---", "applies_to: x", "---", "body")
		require.Equal(t, in, fromKnowledgeContent(t, layout.Agent("reviewer.md"), in))
	})
	t.Run("extra claude section is emitted in place", func(t *testing.T) {
		in := doc("---", "name: a", "extra:", "  claude:", "    model: opus", "", "    tools:", "      - Read", "description: d", "---", "body")
		want := doc("---", "name: a", "model: opus", "", "tools:", "  - Read", "description: d", "---", "body")
		require.Equal(t, want, fromKnowledgeContent(t, layout.Agent("reviewer.md"), in))
	})
	t.Run("sections of other tools are dropped", func(t *testing.T) {
		in := doc("---", "name: a", "extra:", "  other-tool:", "    foo: 1", "  claude:", "    model: opus", "  third:", "    bar: 2", "---", "body")
		want := doc("---", "name: a", "model: opus", "---", "body")
		require.Equal(t, want, fromKnowledgeContent(t, layout.Agent("reviewer.md"), in))
	})
	t.Run("extra with only other tools emits nothing", func(t *testing.T) {
		in := doc("---", "name: a", "extra:", "  other-tool:", "    foo: 1", "---", "body")
		want := doc("---", "name: a", "---", "body")
		require.Equal(t, want, fromKnowledgeContent(t, layout.Agent("reviewer.md"), in))
	})
	t.Run("nested extra restores the original extra key", func(t *testing.T) {
		in := doc("---", "name: a", "extra:", "  claude:", "    extra:", "      foo: 1", "---", "body")
		want := doc("---", "name: a", "extra:", "  foo: 1", "---", "body")
		require.Equal(t, want, fromKnowledgeContent(t, layout.Agent("reviewer.md"), in))
	})
	t.Run("description with colon stays verbatim", func(t *testing.T) {
		in := doc("---", "description: Check: things", "---", "body")
		require.Equal(t, in, fromKnowledgeContent(t, layout.Skill("deploy-checks"), in))
	})
	t.Run("no frontmatter unchanged", func(t *testing.T) {
		in := doc("# Title", "type: x")
		require.Equal(t, in, fromKnowledgeContent(t, notePath, in))
	})
	t.Run("crlf unchanged", func(t *testing.T) {
		in := "---\r\ntype: x\r\n---\r\nbody\r\n"
		require.Equal(t, in, fromKnowledgeContent(t, notePath, in))
	})
}

func TestFromKnowledgeMalformedExtra(t *testing.T) {
	malformed := func(t *testing.T, extra ...string) {
		t.Helper()
		lines := append([]string{"---", "name: a"}, extra...)
		lines = append(lines, "---", "body")
		_, err := claude.New().FromKnowledge([]tooladapter.Entry{{Path: layout.Agent("reviewer.md"), Content: []byte(doc(lines...))}})
		require.ErrorIs(t, err, tooladapter.ErrMalformed)
	}
	t.Run("inline value", func(t *testing.T) { malformed(t, "extra: x") })
	t.Run("trailing space after key", func(t *testing.T) { malformed(t, "extra: ", "  claude:", "    a: 1") })
	t.Run("content before any section", func(t *testing.T) { malformed(t, "extra:", "    a: 1") })
	t.Run("blank line before any section", func(t *testing.T) { malformed(t, "extra:", "", "  claude:") })
	t.Run("section content indented too little", func(t *testing.T) { malformed(t, "extra:", "  claude:", "   a: 1") })
	t.Run("section header with value", func(t *testing.T) { malformed(t, "extra:", "  claude: x") })
	t.Run("malformed section of another tool", func(t *testing.T) { malformed(t, "extra:", "  other:", "   a: 1") })
}

func TestFromKnowledgeTopicLinks(t *testing.T) {
	t.Run("note links become tool links", func(t *testing.T) {
		in := "See [[" + layout.Note("alpha-project", "deploy.md") + "]].\n"
		require.Equal(t, "See [[projects/alpha-project/memory/deploy.md]].\n", fromKnowledgeContent(t, layout.Topic("release"), in))
	})
	t.Run("other links untouched", func(t *testing.T) {
		in := "[[" + layout.Topic("other") + "]] [[" + layout.Rule("go.md") + "]] [[plain]] [[" + machinelayout.NotesIndex("alpha-project") + "]]\n"
		require.Equal(t, in, fromKnowledgeContent(t, layout.Topic("release"), in))
	})
	t.Run("links outside topics untouched", func(t *testing.T) {
		in := "[[" + layout.Note("alpha-project", "deploy.md") + "]]\n"
		require.Equal(t, in, fromKnowledgeContent(t, layout.Rule("go.md"), in))
	})
}

func TestRoundTrip(t *testing.T) {
	roundTrip := func(t *testing.T, file tooladapter.File) {
		t.Helper()
		adapter := claude.New()
		entries, err := adapter.ToKnowledge(file)
		require.NoError(t, err)
		files, err := adapter.FromKnowledge(entries)
		require.NoError(t, err)
		index := slices.IndexFunc(files, func(f tooladapter.File) bool { return f.Path == file.Path })
		require.GreaterOrEqual(t, index, 0)
		require.Equal(t, string(file.Content), string(files[index].Content))
	}
	t.Run("instructions", func(t *testing.T) {
		roundTrip(t, tooladapter.File{Path: "global/CLAUDE.md", Content: []byte(doc("# Alpha", "model: x"))})
	})
	t.Run("rule", func(t *testing.T) {
		content := doc("---", "description: Go rules", "paths:", "  - \"**/*.go\"", "alwaysApply: false", "---", "# Go", "body")
		roundTrip(t, tooladapter.File{Path: "global/rules/go.md", Content: []byte(content)})
	})
	t.Run("skill", func(t *testing.T) {
		content := doc("---", "name: deploy-checks", "description: Check: things", "allowed-tools: Read, Grep", "---", "body")
		roundTrip(t, tooladapter.File{Path: "global/skills/deploy-checks/SKILL.md", Content: []byte(content)})
	})
	t.Run("skill file", func(t *testing.T) {
		roundTrip(t, tooladapter.File{Path: "global/skills/deploy-checks/scripts/run.sh", Content: []byte("#!/bin/sh\n---\n")})
	})
	t.Run("agent", func(t *testing.T) {
		content := doc("---", "name: reviewer", "description: Reviews", "model: opus", "permissionMode: plan", "tools:", "  - Read", "---", "body")
		roundTrip(t, tooladapter.File{Path: "global/agents/reviewer.md", Content: []byte(content)})
	})
	t.Run("note with metadata", func(t *testing.T) {
		content := doc("---", "name: deploy", "description: d", "metadata:", "  type: feedback", "---", "body")
		roundTrip(t, tooladapter.File{Path: "projects/alpha-project/memory/deploy.md", Content: []byte(content)})
	})
	t.Run("note with tool-only keys", func(t *testing.T) {
		content := doc("---", "name: deploy", "originSessionId: abc", "---", "body")
		roundTrip(t, tooladapter.File{Path: "projects/alpha-project/memory/deploy.md", Content: []byte(content)})
	})
	t.Run("topic with note link", func(t *testing.T) {
		content := doc("---", "name: release", "---", "See [[projects/alpha-project/memory/deploy.md]] and [[other]].")
		roundTrip(t, tooladapter.File{Path: "topics/release.md", Content: []byte(content)})
	})
	t.Run("topics index", func(t *testing.T) {
		roundTrip(t, tooladapter.File{Path: "topics/INDEX.md", Content: []byte("- [[release]]\n")})
	})
}

func TestToKnowledgeReservedSkillFileName(t *testing.T) {
	t.Run("lowercase skill file next to the skill file is malformed", func(t *testing.T) {
		entries, err := claude.New().ToKnowledge(tooladapter.File{Path: "global/skills/x/skill.md", Content: []byte("x")})
		require.ErrorIs(t, err, tooladapter.ErrUnknownPath)
		require.Nil(t, entries)
	})
	t.Run("nested file with the same name is stored", func(t *testing.T) {
		entries, err := claude.New().ToKnowledge(tooladapter.File{Path: "global/skills/x/sub/skill.md", Content: []byte("x")})
		require.NoError(t, err)
		require.Equal(t, layout.SkillFile("x", "sub/skill.md"), entries[0].Path)
	})
}

func TestToKnowledgePath(t *testing.T) {
	toKnowledgePath := claude.New().ToKnowledgePath
	t.Run("instructions", func(t *testing.T) {
		got, ok := toKnowledgePath("global/CLAUDE.md")
		require.True(t, ok)
		require.Equal(t, layout.Instructions(), got)
	})
	t.Run("rule", func(t *testing.T) {
		got, ok := toKnowledgePath("global/rules/go.md")
		require.True(t, ok)
		require.Equal(t, layout.Rule("go.md"), got)
	})
	t.Run("skill", func(t *testing.T) {
		got, ok := toKnowledgePath("global/skills/deploy-checks/SKILL.md")
		require.True(t, ok)
		require.Equal(t, layout.Skill("deploy-checks"), got)
	})
	t.Run("skill file", func(t *testing.T) {
		got, ok := toKnowledgePath("global/skills/deploy-checks/scripts/run.sh")
		require.True(t, ok)
		require.Equal(t, layout.SkillFile("deploy-checks", "scripts/run.sh"), got)
	})
	t.Run("agent", func(t *testing.T) {
		got, ok := toKnowledgePath("global/agents/reviewer.md")
		require.True(t, ok)
		require.Equal(t, layout.Agent("reviewer.md"), got)
	})
	t.Run("note", func(t *testing.T) {
		got, ok := toKnowledgePath("projects/alpha-project/memory/deploy.md")
		require.True(t, ok)
		require.Equal(t, layout.Note("alpha-project", "deploy.md"), got)
	})
	t.Run("topic", func(t *testing.T) {
		got, ok := toKnowledgePath("topics/release.md")
		require.True(t, ok)
		require.Equal(t, layout.Topic("release"), got)
	})
	t.Run("topics index", func(t *testing.T) {
		got, ok := toKnowledgePath("topics/INDEX.md")
		require.True(t, ok)
		require.Equal(t, layout.TopicsIndex(), got)
	})
	t.Run("notes index", func(t *testing.T) {
		_, ok := toKnowledgePath("projects/alpha-project/memory/MEMORY.md")
		require.False(t, ok)
	})
	t.Run("unknown path", func(t *testing.T) {
		_, ok := toKnowledgePath("global/settings.json")
		require.False(t, ok)
	})
	t.Run("malformed path", func(t *testing.T) {
		_, ok := toKnowledgePath("global/../CLAUDE.md")
		require.False(t, ok)
	})
	t.Run("reserved skill file name", func(t *testing.T) {
		_, ok := toKnowledgePath("global/skills/x/skill.md")
		require.False(t, ok)
	})
}

func TestFromKnowledgePath(t *testing.T) {
	fromKnowledgePath := claude.New().FromKnowledgePath
	t.Run("instructions", func(t *testing.T) {
		got, ok := fromKnowledgePath(layout.Instructions())
		require.True(t, ok)
		require.Equal(t, "global/CLAUDE.md", got)
	})
	t.Run("rule", func(t *testing.T) {
		got, ok := fromKnowledgePath(layout.Rule("go.md"))
		require.True(t, ok)
		require.Equal(t, "global/rules/go.md", got)
	})
	t.Run("skill", func(t *testing.T) {
		got, ok := fromKnowledgePath(layout.Skill("deploy-checks"))
		require.True(t, ok)
		require.Equal(t, "global/skills/deploy-checks/SKILL.md", got)
	})
	t.Run("skill file", func(t *testing.T) {
		got, ok := fromKnowledgePath(layout.SkillFile("deploy-checks", "scripts/run.sh"))
		require.True(t, ok)
		require.Equal(t, "global/skills/deploy-checks/scripts/run.sh", got)
	})
	t.Run("agent", func(t *testing.T) {
		got, ok := fromKnowledgePath(layout.Agent("reviewer.md"))
		require.True(t, ok)
		require.Equal(t, "global/agents/reviewer.md", got)
	})
	t.Run("note", func(t *testing.T) {
		got, ok := fromKnowledgePath(layout.Note("alpha-project", "deploy.md"))
		require.True(t, ok)
		require.Equal(t, "projects/alpha-project/memory/deploy.md", got)
	})
	t.Run("topic", func(t *testing.T) {
		got, ok := fromKnowledgePath(layout.Topic("release"))
		require.True(t, ok)
		require.Equal(t, "topics/release.md", got)
	})
	t.Run("topics index", func(t *testing.T) {
		got, ok := fromKnowledgePath(layout.TopicsIndex())
		require.True(t, ok)
		require.Equal(t, "topics/INDEX.md", got)
	})
	t.Run("archived note", func(t *testing.T) {
		_, ok := fromKnowledgePath(layout.ArchivedNote("alpha-project", "old.md"))
		require.False(t, ok)
	})
	t.Run("plain", func(t *testing.T) {
		_, ok := fromKnowledgePath(layout.PlainFile("scratch", "a.txt"))
		require.False(t, ok)
	})
	t.Run("legacy notes index", func(t *testing.T) {
		_, ok := fromKnowledgePath(machinelayout.NotesIndex("alpha-project"))
		require.False(t, ok)
	})
	t.Run("other", func(t *testing.T) {
		_, ok := fromKnowledgePath("unknown/place.md")
		require.False(t, ok)
	})
}

func TestReservesNoteFile(t *testing.T) {
	t.Run("notes index name", func(t *testing.T) {
		require.True(t, claude.New().ReservesNoteFile("MEMORY.md"))
	})
	t.Run("case insensitive", func(t *testing.T) {
		require.True(t, claude.New().ReservesNoteFile("memory.MD"))
	})
	t.Run("other note", func(t *testing.T) {
		require.False(t, claude.New().ReservesNoteFile("deploy.md"))
	})
}

const (
	claudeNoteHead  = "---\nname: names-explain-themselves\ndescription: \"Interface and function names must be clear without a comment\"\n"
	claudeNoteBlock = "metadata:\n  node_type: memory\n  type: feedback\n  originSessionId: a1b2c3d4\n  modified: 2026-12-15T15:58:33.482Z\n"
)

func TestClaudeCodeMetadataBlock(t *testing.T) {
	notePath := layout.Note("alpha-project", "a.md")
	machinePath := "projects/alpha-project/memory/a.md"
	note := claudeNoteHead + claudeNoteBlock + "---\nbody\n"
	t.Run("to knowledge yields type and keeps block in extra", func(t *testing.T) {
		want := claudeNoteHead + "type: feedback\nextra:\n  claude:\n    metadata:\n      node_type: memory\n      type: feedback\n      originSessionId: a1b2c3d4\n      modified: 2026-12-15T15:58:33.482Z\n---\nbody\n"
		require.Equal(t, want, toKnowledgeContent(t, machinePath, note))
	})
	t.Run("round trip is exact", func(t *testing.T) {
		require.Equal(t, note, fromKnowledgeContent(t, notePath, toKnowledgeContent(t, machinePath, note)))
	})
	t.Run("changed store type rewrites only the type line", func(t *testing.T) {
		store := strings.Replace(toKnowledgeContent(t, machinePath, note), "type: feedback\nextra", "type: project\nextra", 1)
		want := claudeNoteHead + strings.Replace(claudeNoteBlock, "type: feedback", "type: project", 1) + "---\nbody\n"
		require.Equal(t, want, fromKnowledgeContent(t, notePath, store))
	})
	t.Run("unknown store type leaves the block untouched", func(t *testing.T) {
		store := strings.Replace(toKnowledgeContent(t, machinePath, note), "type: feedback\nextra", "type: unknown\nextra", 1)
		require.Equal(t, note, fromKnowledgeContent(t, notePath, store))
	})
	t.Run("unknown store type without metadata writes nothing", func(t *testing.T) {
		store := doc("---", "name: a", "type: unknown", "---", "body")
		require.Equal(t, doc("---", "name: a", "---", "body"), fromKnowledgeContent(t, notePath, store))
	})
	t.Run("block without type yields no top-level type", func(t *testing.T) {
		in := doc("---", "name: a", "metadata:", "  node_type: memory", "  modified: x", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		require.NotContains(t, store, "\ntype:")
		require.Equal(t, in, fromKnowledgeContent(t, notePath, store))
	})
	t.Run("store type is inserted into a block without type", func(t *testing.T) {
		in := doc("---", "name: a", "metadata:", "  node_type: memory", "---", "body")
		store := strings.Replace(toKnowledgeContent(t, machinePath, in), "name: a\n", "name: a\ntype: user\n", 1)
		want := doc("---", "name: a", "metadata:", "  type: user", "  node_type: memory", "---", "body")
		require.Equal(t, want, fromKnowledgeContent(t, notePath, store))
	})
	t.Run("unknown keys in any order round trip", func(t *testing.T) {
		in := doc("---", "name: a", "metadata:", "  future: 1", "  type: reference", "  other:", "    nested: y", "  zeta: z", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		require.Contains(t, store, "\ntype: reference\n")
		require.Equal(t, in, fromKnowledgeContent(t, notePath, store))
	})
	t.Run("type needing quotes stays valid and round trips", func(t *testing.T) {
		in := claudeNoteHead + "metadata:\n  type: \"a: b\"\n  node_type: memory\n---\nbody\n"
		store := toKnowledgeContent(t, machinePath, in)
		parsed, err := frontmatter.Parse([]byte(store))
		require.NoError(t, err)
		require.Equal(t, "a: b", parsed.Type)
		require.Equal(t, in, fromKnowledgeContent(t, notePath, store))
	})
	t.Run("changed store type needing quotes is written quoted", func(t *testing.T) {
		store := strings.Replace(toKnowledgeContent(t, machinePath, note), "type: feedback\nextra", "type: \"a: b\"\nextra", 1)
		want := claudeNoteHead + strings.Replace(claudeNoteBlock, "type: feedback", "type: 'a: b'", 1) + "---\nbody\n"
		require.Equal(t, want, fromKnowledgeContent(t, notePath, store))
	})
	t.Run("sequence block stays and the store type is a top-level line", func(t *testing.T) {
		store := doc("---", "name: a", "type: user", "extra:", "  claude:", "    metadata:", "      - x", "      - y", "---", "body")
		want := doc("---", "name: a", "type: user", "metadata:", "  - x", "  - y", "---", "body")
		require.Equal(t, want, fromKnowledgeContent(t, notePath, store))
	})
	t.Run("stored flow mapping takes the store type inside the block", func(t *testing.T) {
		store := doc("---", "name: a", "type: feedback", "extra:", "  claude:", "    metadata: {a: 1}", "---", "body")
		want := doc("---", "name: a", "metadata:", "  type: feedback", "  a: 1", "---", "body")
		require.Equal(t, want, fromKnowledgeContent(t, notePath, store))
		block := doc("---", "name: a", "type: feedback", "extra:", "  claude:", "    metadata:", "      type: feedback", "      a: 1", "---", "body")
		require.Equal(t, block, toKnowledgeContent(t, machinePath, want))
	})
	t.Run("two-line quoted type keeps raw text and round trips", func(t *testing.T) {
		in := doc("---", "metadata:", "  type: \"feedback\"", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		require.Equal(t, doc("---", "type: \"feedback\"", "---", "body"), store)
		require.Equal(t, in, fromKnowledgeContent(t, notePath, store))
	})
	t.Run("two-line type with comment keeps raw text and round trips", func(t *testing.T) {
		in := doc("---", "metadata:", "  type: feedback # note", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		require.Equal(t, doc("---", "type: feedback # note", "---", "body"), store)
		require.Equal(t, in, fromKnowledgeContent(t, notePath, store))
	})
	t.Run("larger block with quoted type stores the parsed value", func(t *testing.T) {
		in := claudeNoteHead + "metadata:\n  node_type: memory\n  type: \"feedback\"\n---\nbody\n"
		store := toKnowledgeContent(t, machinePath, in)
		require.Contains(t, store, "\ntype: feedback\nextra:")
		require.Equal(t, in, fromKnowledgeContent(t, notePath, store))
	})
	t.Run("unusable two-line type values stay out of the store type", func(t *testing.T) {
		for _, value := range []string{"[a, b]", "\"feedback", "|", ""} {
			in := doc("---", "name: a", "metadata:", "  type: "+value, "---", "body")
			store := toKnowledgeContent(t, machinePath, in)
			require.NotContains(t, store, "\ntype:")
			require.Equal(t, in, fromKnowledgeContent(t, notePath, store))
		}
	})
}

func TestToKnowledgeFlowMetadata(t *testing.T) {
	notePath := layout.Note("alpha-project", "a.md")
	machinePath := "projects/alpha-project/memory/a.md"
	flow := doc("---", "name: a", "metadata: {type: feedback, originSessionId: a1b2c3d4}", "---", "body")
	block := doc("---", "name: a", "metadata:", "  type: feedback", "  originSessionId: a1b2c3d4", "---", "body")
	blockStore := doc("---", "name: a", "type: feedback", "extra:", "  claude:", "    metadata:", "      type: feedback", "      originSessionId: a1b2c3d4", "---", "body")
	t.Run("only type drops metadata and renders the two-line block back", func(t *testing.T) {
		in := doc("---", "name: a", "metadata: {type: feedback}", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		require.Equal(t, doc("---", "name: a", "type: feedback", "---", "body"), store)
		require.Equal(t, doc("---", "name: a", "metadata:", "  type: feedback", "---", "body"), fromKnowledgeContent(t, notePath, store))
	})
	t.Run("extra keys are kept in block form under extra", func(t *testing.T) {
		require.Equal(t, blockStore, toKnowledgeContent(t, machinePath, flow))
		require.Equal(t, block, fromKnowledgeContent(t, notePath, blockStore))
	})
	t.Run("changed store type lands in the block and is a fixpoint", func(t *testing.T) {
		store := strings.Replace(toKnowledgeContent(t, machinePath, flow), "type: feedback\nextra", "type: project\nextra", 1)
		machine := fromKnowledgeContent(t, notePath, store)
		require.Equal(t, strings.Replace(block, "type: feedback", "type: project", 1), machine)
		require.Equal(t, machine, fromKnowledgeContent(t, notePath, toKnowledgeContent(t, machinePath, machine)))
	})
	t.Run("nested sequence is unchanged", func(t *testing.T) {
		in := doc("---", "name: a", "metadata: {type: feedback, tags: [alpha, beta]}", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		require.Contains(t, store, "    "+"metadata: {type: feedback, tags: [alpha, beta]}"+"\n")
		require.Contains(t, fromKnowledgeContent(t, notePath, store), "\n"+"metadata: {type: feedback, tags: [alpha, beta]}"+"\n")
	})
	t.Run("nested mapping is unchanged", func(t *testing.T) {
		in := doc("---", "name: a", "metadata: {type: feedback, more: {a: b}}", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		require.Contains(t, store, "    "+"metadata: {type: feedback, more: {a: b}}"+"\n")
		require.Contains(t, fromKnowledgeContent(t, notePath, store), "\n"+"metadata: {type: feedback, more: {a: b}}"+"\n")
	})
	t.Run("inline comment is unchanged", func(t *testing.T) {
		in := doc("---", "name: a", "metadata: {type: feedback, a: b} # inline", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		require.Contains(t, store, "    "+"metadata: {type: feedback, a: b} # inline"+"\n")
		require.Contains(t, fromKnowledgeContent(t, notePath, store), "\n"+"metadata: {type: feedback, a: b} # inline"+"\n")
	})
	t.Run("anchor on the mapping is unchanged", func(t *testing.T) {
		in := doc("---", "name: a", "metadata: &m {type: feedback, a: b}", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		require.Contains(t, store, "    "+"metadata: &m {type: feedback, a: b}"+"\n")
		require.Contains(t, fromKnowledgeContent(t, notePath, store), "\n"+"metadata: &m {type: feedback, a: b}"+"\n")
	})
	t.Run("anchor on a value is unchanged", func(t *testing.T) {
		in := doc("---", "name: a", "metadata: {type: feedback, a: &v b}", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		require.Contains(t, store, "    "+"metadata: {type: feedback, a: &v b}"+"\n")
		require.Contains(t, fromKnowledgeContent(t, notePath, store), "\n"+"metadata: {type: feedback, a: &v b}"+"\n")
	})
	t.Run("tag on the mapping is unchanged", func(t *testing.T) {
		in := doc("---", "name: a", "metadata: !!map {type: feedback, a: b}", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		require.Contains(t, store, "    "+"metadata: !!map {type: feedback, a: b}"+"\n")
		require.Contains(t, fromKnowledgeContent(t, notePath, store), "\n"+"metadata: !!map {type: feedback, a: b}"+"\n")
	})
	t.Run("tag on a value is unchanged", func(t *testing.T) {
		in := doc("---", "name: a", "metadata: {type: feedback, a: !!str b}", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		require.Contains(t, store, "    "+"metadata: {type: feedback, a: !!str b}"+"\n")
		require.Contains(t, fromKnowledgeContent(t, notePath, store), "\n"+"metadata: {type: feedback, a: !!str b}"+"\n")
	})
	t.Run("key without value is unchanged", func(t *testing.T) {
		in := doc("---", "name: a", "metadata: {type: feedback, a}", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		require.Contains(t, store, "    "+"metadata: {type: feedback, a}"+"\n")
		require.Contains(t, fromKnowledgeContent(t, notePath, store), "\n"+"metadata: {type: feedback, a}"+"\n")
	})
	t.Run("escaped line break in a value is unchanged", func(t *testing.T) {
		in := doc("---", "name: a", "metadata: {type: feedback, a: \"b\\nc\"}", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		require.Contains(t, store, "    "+"metadata: {type: feedback, a: \"b\\nc\"}"+"\n")
		require.Contains(t, fromKnowledgeContent(t, notePath, store), "\n"+"metadata: {type: feedback, a: \"b\\nc\"}"+"\n")
	})
	t.Run("indented comment on its own line is unchanged", func(t *testing.T) {
		in := doc("---", "metadata: {type: feedback, a: b}", "  # own line", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		require.Contains(t, store, "    metadata: {type: feedback, a: b}\n      # own line\n")
		require.Contains(t, fromKnowledgeContent(t, notePath, store), "metadata: {type: feedback, a: b}\n  # own line\n")
	})
	t.Run("plain question mark value is unchanged", func(t *testing.T) {
		in := doc("---", "name: a", "metadata: {type: user, a: ?}", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		parsed, err := frontmatter.Parse([]byte(store))
		require.NoError(t, err)
		require.Equal(t, "user", parsed.Type)
		require.Contains(t, store, "    "+"metadata: {type: user, a: ?}"+"\n")
		require.Contains(t, fromKnowledgeContent(t, notePath, store), "\n"+"metadata: {type: user, a: ?}"+"\n")
	})
	t.Run("plain value with a line separator is unchanged", func(t *testing.T) {
		in := doc("---", "name: a", "metadata: {type: user, a: b\u20281}", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		parsed, err := frontmatter.Parse([]byte(store))
		require.NoError(t, err)
		require.Equal(t, "user", parsed.Type)
		require.Contains(t, store, "    "+"metadata: {type: user, a: b\u20281}"+"\n")
		require.Contains(t, fromKnowledgeContent(t, notePath, store), "\n"+"metadata: {type: user, a: b\u20281}"+"\n")
	})
	t.Run("plain key with a line separator is unchanged", func(t *testing.T) {
		line := "metadata: {type: user, b\u20281: c}"
		store := toKnowledgeContent(t, machinePath, doc("---", "name: a", line, "---", "body"))
		require.Contains(t, store, "    "+line+"\n")
		require.Contains(t, fromKnowledgeContent(t, notePath, store), "\n"+line+"\n")
	})
	t.Run("plain question mark inside a word is still converted", func(t *testing.T) {
		in := doc("---", "metadata: {type: user, a: b?}", "---", "body")
		want := doc("---", "metadata:", "  type: user", "  a: b?", "---", "body")
		require.Equal(t, want, fromKnowledgeContent(t, notePath, toKnowledgeContent(t, machinePath, in)))
	})
	t.Run("plain non-BMP value is written as is", func(t *testing.T) {
		in := doc("---", "metadata: {type: feedback, a: é🎉}", "---", "body")
		want := doc("---", "metadata:", "  type: feedback", "  a: é🎉", "---", "body")
		require.Equal(t, want, fromKnowledgeContent(t, notePath, toKnowledgeContent(t, machinePath, in)))
	})
	t.Run("quoted non-BMP value is written unescaped", func(t *testing.T) {
		in := doc("---", "metadata: {type: feedback, \"a\": \"é🎉 it's\"}", "---", "body")
		want := doc("---", "metadata:", "  type: feedback", "  a: 'é🎉 it''s'", "---", "body")
		machine := fromKnowledgeContent(t, notePath, toKnowledgeContent(t, machinePath, in))
		require.Equal(t, want, machine)
		require.True(t, frontmatter.Extends([]byte(in), []byte(machine)))
	})
	t.Run("scalar types and quoted strings keep their values", func(t *testing.T) {
		in := doc("---", "metadata: {type: feedback, n: 1, t: 2026-12-15T15:58:33.482Z, z: ~, q: \"1\", c: 'a: b'}", "---", "body")
		want := doc("---", "metadata:", "  type: feedback", "  n: 1", "  t: 2026-12-15T15:58:33.482Z", "  z: ~", "  q: \"1\"", "  c: 'a: b'", "---", "body")
		machine := fromKnowledgeContent(t, notePath, toKnowledgeContent(t, machinePath, in))
		require.Equal(t, want, machine)
		require.True(t, frontmatter.Extends([]byte(in), []byte(machine)))
		require.True(t, frontmatter.Extends([]byte(machine), []byte(in)))
	})
	t.Run("block form is unchanged", func(t *testing.T) {
		require.Equal(t, blockStore, toKnowledgeContent(t, machinePath, block))
		require.Equal(t, block, fromKnowledgeContent(t, notePath, blockStore))
	})
	t.Run("empty flow mapping is unchanged", func(t *testing.T) {
		in := doc("---", "name: a", "metadata: {}", "---", "body")
		want := doc("---", "name: a", "extra:", "  claude:", "    metadata: {}", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, machinePath, in))
	})
}

func TestOldFlowStoreShapes(t *testing.T) {
	notePath := layout.Note("alpha-project", "a.md")
	machinePath := "projects/alpha-project/memory/a.md"
	shapeA := doc("---", "name: a", "type: user", "extra:", "  claude:", "    metadata: {type: user}", "---", "body")
	shapeC := doc("---", "name: a", "type: user", "extra:", "  claude:", "    metadata: {type: user, a: b}", "---", "body")
	roundTrip := func(t *testing.T, store string) string {
		t.Helper()
		return toKnowledgeContent(t, machinePath, fromKnowledgeContent(t, notePath, store))
	}
	t.Run("type only shape converges to the top-level type and drops extra", func(t *testing.T) {
		require.Equal(t, doc("---", "name: a", "type: user", "---", "body"), roundTrip(t, shapeA))
	})
	t.Run("changed store type survives the round trip", func(t *testing.T) {
		store := strings.Replace(shapeA, "type: user\nextra", "type: project\nextra", 1)
		require.Equal(t, doc("---", "name: a", "metadata:", "  type: project", "---", "body"), fromKnowledgeContent(t, notePath, store))
		require.Equal(t, doc("---", "name: a", "type: project", "---", "body"), roundTrip(t, store))
	})
	t.Run("shape with more keys has one type on the machine and no extra type", func(t *testing.T) {
		require.Equal(t, doc("---", "name: a", "metadata:", "  type: user", "  a: b", "---", "body"), fromKnowledgeContent(t, notePath, shapeC))
		want := doc("---", "name: a", "type: user", "extra:", "  claude:", "    metadata:", "      type: user", "      a: b", "---", "body")
		require.Equal(t, want, roundTrip(t, shapeC))
	})
}

func TestTypeFixpoint(t *testing.T) {
	notePath := layout.Note("alpha-project", "a.md")
	machinePath := "projects/alpha-project/memory/a.md"
	pass := func(t *testing.T, store string) (string, string) {
		t.Helper()
		machine := fromKnowledgeContent(t, notePath, store)
		return machine, toKnowledgeContent(t, machinePath, machine)
	}
	requireStable := func(t *testing.T, store, typeLine string) {
		t.Helper()
		firstMachine, first := pass(t, store)
		secondMachine, second := pass(t, first)
		thirdMachine, third := pass(t, second)
		require.Equal(t, store, first)
		require.Equal(t, first, second)
		require.Equal(t, first, third)
		require.Equal(t, firstMachine, secondMachine)
		require.Equal(t, firstMachine, thirdMachine)
		require.Equal(t, 1, strings.Count(firstMachine, "\ntype:"))
		require.Contains(t, firstMachine, "\n"+typeLine+"\n")
	}
	t.Run("nested sequence with a different type", func(t *testing.T) {
		store := doc("---", "name: a", "type: project", "extra:", "  claude:", "    "+"metadata: {type: user, tags: [x]}", "---", "body")
		requireStable(t, store, "type: project")
	})
	t.Run("nested type equal to the store type", func(t *testing.T) {
		store := doc("---", "name: a", "type: user", "extra:", "  claude:", "    "+"metadata: {type: user, tags: [x]}", "---", "body")
		requireStable(t, store, "type: user")
	})
	t.Run("trailing inline comment", func(t *testing.T) {
		store := doc("---", "name: a", "type: project", "extra:", "  claude:", "    "+"metadata: {type: user, a: b} # c", "---", "body")
		requireStable(t, store, "type: project")
	})
	t.Run("not a number value", func(t *testing.T) {
		store := doc("---", "name: a", "type: project", "extra:", "  claude:", "    "+"metadata: {type: user, a: .nan}", "---", "body")
		requireStable(t, store, "type: project")
	})
	t.Run("unknown store type with a mapping without type is dropped once", func(t *testing.T) {
		store := doc("---", "name: a", "type: unknown", "extra:", "  claude:", "    metadata: {a: b}", "---", "body")
		want := doc("---", "name: a", "extra:", "  claude:", "    metadata:", "      a: b", "---", "body")
		firstMachine, first := pass(t, store)
		secondMachine, second := pass(t, first)
		_, third := pass(t, second)
		require.Equal(t, want, first)
		require.Equal(t, first, second)
		require.Equal(t, first, third)
		require.Equal(t, firstMachine, secondMachine)
		require.NotContains(t, firstMachine, "\ntype:")
	})
	t.Run("stale tool type does not override the store type", func(t *testing.T) {
		store := doc("---", "name: a", "type: feedback", "extra:", "  claude:", "    type: project", "    metadata:", "      type: feedback", "      a: b", "---", "body")
		machine, first := pass(t, store)
		require.Equal(t, doc("---", "name: a", "metadata:", "  type: feedback", "  a: b", "---", "body"), machine)
		_, second := pass(t, first)
		require.Equal(t, first, second)
		require.Contains(t, first, "\ntype: feedback\n")
	})
	t.Run("repeated top-level type lines collapse to the first", func(t *testing.T) {
		in := doc("---", "type: project", "metadata: {type: user, tags: [x]}", "type: user", "---", "body")
		want := doc("---", "type: project", "extra:", "  claude:", "    metadata: {type: user, tags: [x]}", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, machinePath, in))
	})
	t.Run("empty top-level type yields to the metadata type", func(t *testing.T) {
		in := doc("---", "type:", "metadata:", "  type: user", "  a: b", "---", "body")
		want := doc("---", "type: user", "extra:", "  claude:", "    metadata:", "      type: user", "      a: b", "---", "body")
		require.Equal(t, want, toKnowledgeContent(t, machinePath, in))
	})
	t.Run("top-level type followed by a blank line stays renderable", func(t *testing.T) {
		in := doc("---", "type: project", "", "metadata:", "  type: user", "  a: b", "---", "body")
		store := toKnowledgeContent(t, machinePath, in)
		require.Contains(t, store, "---\ntype: project\nextra:")
		require.Contains(t, fromKnowledgeContent(t, notePath, store), "  type: project\n")
	})
}
