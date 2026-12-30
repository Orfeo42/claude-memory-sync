package machinestore_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinelayout"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/tooladapter"
	"claude-memory-sync/internal/tooladapter/claude"
	"claude-memory-sync/internal/tooladapter/supported"
)

type secondAdapter struct {
	conflictingFile tooladapter.File
}

func (secondAdapter) Tool() string {
	return "second"
}

func (secondAdapter) ToKnowledge(tooladapter.File) ([]tooladapter.Entry, error) {
	return []tooladapter.Entry{}, nil
}

func (a secondAdapter) FromKnowledge(entries []tooladapter.Entry) ([]tooladapter.File, error) {
	if len(entries) == 1 && entries[0].Path == layout.Instructions() {
		return []tooladapter.File{a.conflictingFile}, nil
	}
	return []tooladapter.File{}, nil
}

func (secondAdapter) ToKnowledgePath(string) (string, bool) {
	return "", false
}

func (secondAdapter) FromKnowledgePath(string) (string, bool) {
	return "", false
}

func (secondAdapter) ReservesNoteFile(file string) bool {
	return file == "RESERVED.md"
}

func (secondAdapter) DerivedFile(string) (tooladapter.File, bool) {
	return tooladapter.File{}, false
}

func (secondAdapter) DerivedFiles([]tooladapter.Entry) []tooladapter.File {
	return nil
}

func clientWithPlainRoot() synclist.Client {
	client := synclist.DefaultClient()
	client.Roots["scripts"] = synclist.Root{Path: "/alpha/scripts", Kind: synclist.KindPlain}
	return client
}

func plainOnlyClient() synclist.Client {
	return synclist.Client{Roots: map[string]synclist.Root{
		"scripts": {Path: "/alpha/scripts", Kind: synclist.KindPlain},
	}}
}

func TestMachineFileToStoreEntries(t *testing.T) {
	converter := machinestore.New(supported.Registry())
	client := clientWithPlainRoot()

	t.Run("claude root instructions", func(t *testing.T) {
		entries, err := converter.MachineFileToStoreEntries(client, "global/CLAUDE.md", []byte("# Alpha\n"))
		require.NoError(t, err)
		require.Equal(t, []tooladapter.Entry{{Path: layout.Instructions(), Content: []byte("# Alpha\n")}}, entries)
	})
	t.Run("claude root rule", func(t *testing.T) {
		entries, err := converter.MachineFileToStoreEntries(client, "global/rules/go.md", []byte("body\n"))
		require.NoError(t, err)
		require.Equal(t, []tooladapter.Entry{{Path: layout.Rule("go.md"), Content: []byte("body\n")}}, entries)
	})
	t.Run("claude root skill", func(t *testing.T) {
		entries, err := converter.MachineFileToStoreEntries(client, "global/skills/alpha-skill/SKILL.md", []byte("body\n"))
		require.NoError(t, err)
		require.Equal(t, []tooladapter.Entry{{Path: layout.Skill("alpha-skill"), Content: []byte("body\n")}}, entries)
	})
	t.Run("claude root agent", func(t *testing.T) {
		entries, err := converter.MachineFileToStoreEntries(client, "global/agents/helper.md", []byte("body\n"))
		require.NoError(t, err)
		require.Equal(t, []tooladapter.Entry{{Path: layout.Agent("helper.md"), Content: []byte("body\n")}}, entries)
	})
	t.Run("claude root note", func(t *testing.T) {
		entries, err := converter.MachineFileToStoreEntries(client, machinelayout.Note("alpha-project", "fact.md"), []byte("body\n"))
		require.NoError(t, err)
		require.Equal(t, []tooladapter.Entry{{Path: layout.Note("alpha-project", "fact.md"), Content: []byte("body\n")}}, entries)
	})
	t.Run("claude root notes index yields no entries", func(t *testing.T) {
		entries, err := converter.MachineFileToStoreEntries(client, machinelayout.NotesIndex("alpha-project"), []byte("# Memory index\n"))
		require.NoError(t, err)
		require.Empty(t, entries)
	})
	t.Run("plain root file is stored unchanged", func(t *testing.T) {
		content := []byte("---\npaths: x\n---\nbody")
		entries, err := converter.MachineFileToStoreEntries(client, "roots/scripts/bin/run.sh", content)
		require.NoError(t, err)
		require.Equal(t, []tooladapter.Entry{{Path: layout.PlainFile("scripts", "bin/run.sh"), Content: content}}, entries)
	})
	t.Run("path outside every root", func(t *testing.T) {
		_, err := converter.MachineFileToStoreEntries(client, "elsewhere/file.md", []byte("x"))
		require.ErrorIs(t, err, machinestore.ErrUnmanagedPath)
	})
	t.Run("plain root path of an unknown root", func(t *testing.T) {
		_, err := converter.MachineFileToStoreEntries(client, "roots/missing/file.md", []byte("x"))
		require.ErrorIs(t, err, machinestore.ErrUnmanagedPath)
	})
	t.Run("client with only a plain root given a global path", func(t *testing.T) {
		_, err := converter.MachineFileToStoreEntries(plainOnlyClient(), "global/CLAUDE.md", []byte("x"))
		require.ErrorIs(t, err, machinestore.ErrUnmanagedPath)
	})
	t.Run("root kind without an adapter", func(t *testing.T) {
		empty := machinestore.New(tooladapter.NewRegistry())
		_, err := empty.MachineFileToStoreEntries(client, "global/CLAUDE.md", []byte("x"))
		require.ErrorIs(t, err, machinestore.ErrUnmanagedPath)
	})
	t.Run("adapter error keeps its sentinel", func(t *testing.T) {
		_, err := converter.MachineFileToStoreEntries(client, "global/rules/notes.txt", []byte("x"))
		require.ErrorIs(t, err, tooladapter.ErrUnknownPath)
	})
}

func TestMachinePathToStorePath(t *testing.T) {
	converter := machinestore.New(supported.Registry())
	client := clientWithPlainRoot()

	t.Run("claude root instructions", func(t *testing.T) {
		storePath, ok := converter.MachinePathToStorePath(client, "global/CLAUDE.md")
		require.True(t, ok)
		require.Equal(t, layout.Instructions(), storePath)
	})
	t.Run("claude root note", func(t *testing.T) {
		storePath, ok := converter.MachinePathToStorePath(client, machinelayout.Note("alpha-project", "fact.md"))
		require.True(t, ok)
		require.Equal(t, layout.Note("alpha-project", "fact.md"), storePath)
	})
	t.Run("notes index has no store path", func(t *testing.T) {
		_, ok := converter.MachinePathToStorePath(client, machinelayout.NotesIndex("alpha-project"))
		require.False(t, ok)
	})
	t.Run("plain root file", func(t *testing.T) {
		storePath, ok := converter.MachinePathToStorePath(client, "roots/scripts/bin/run.sh")
		require.True(t, ok)
		require.Equal(t, layout.PlainFile("scripts", "bin/run.sh"), storePath)
	})
	t.Run("path outside every root", func(t *testing.T) {
		_, ok := converter.MachinePathToStorePath(client, "elsewhere/file.md")
		require.False(t, ok)
	})
	t.Run("client with only a plain root given a global path", func(t *testing.T) {
		_, ok := converter.MachinePathToStorePath(plainOnlyClient(), "global/CLAUDE.md")
		require.False(t, ok)
	})
	t.Run("root kind without an adapter", func(t *testing.T) {
		empty := machinestore.New(tooladapter.NewRegistry())
		_, ok := empty.MachinePathToStorePath(client, "global/CLAUDE.md")
		require.False(t, ok)
	})
	t.Run("adapter rejects the path", func(t *testing.T) {
		_, ok := converter.MachinePathToStorePath(client, "global/rules/notes.txt")
		require.False(t, ok)
	})
}

func TestDerivedMachineFile(t *testing.T) {
	converter := machinestore.New(supported.Registry())
	client := clientWithPlainRoot()

	t.Run("claude root notes index", func(t *testing.T) {
		indexPath := machinelayout.NotesIndex("alpha-project")
		file, ok := converter.DerivedMachineFile(client, indexPath)
		require.True(t, ok)
		require.Equal(t, indexPath, file.Path)
		require.Equal(t, "# Memory index\n", string(file.Content))
	})
	t.Run("claude root note", func(t *testing.T) {
		_, ok := converter.DerivedMachineFile(client, machinelayout.Note("alpha-project", "fact.md"))
		require.False(t, ok)
	})
	t.Run("plain root file", func(t *testing.T) {
		_, ok := converter.DerivedMachineFile(client, "roots/scripts/bin/run.sh")
		require.False(t, ok)
	})
	t.Run("path outside every root", func(t *testing.T) {
		_, ok := converter.DerivedMachineFile(client, "elsewhere/file.md")
		require.False(t, ok)
	})
	t.Run("client with only a plain root given a notes index", func(t *testing.T) {
		_, ok := converter.DerivedMachineFile(plainOnlyClient(), machinelayout.NotesIndex("alpha-project"))
		require.False(t, ok)
	})
	t.Run("root kind without an adapter", func(t *testing.T) {
		empty := machinestore.New(tooladapter.NewRegistry())
		_, ok := empty.DerivedMachineFile(client, machinelayout.NotesIndex("alpha-project"))
		require.False(t, ok)
	})
}

func TestStorePathToMachinePath(t *testing.T) {
	converter := machinestore.New(supported.Registry())

	t.Run("plain file", func(t *testing.T) {
		machinePath, ok := converter.StorePathToMachinePath(layout.PlainFile("scripts", "bin/run.sh"))
		require.True(t, ok)
		require.Equal(t, "roots/scripts/bin/run.sh", machinePath)
	})
	t.Run("instructions", func(t *testing.T) {
		machinePath, ok := converter.StorePathToMachinePath(layout.Instructions())
		require.True(t, ok)
		require.Equal(t, machinelayout.Instructions(), machinePath)
	})
	t.Run("rule", func(t *testing.T) {
		machinePath, ok := converter.StorePathToMachinePath(layout.Rule("go.md"))
		require.True(t, ok)
		require.Equal(t, "global/rules/go.md", machinePath)
	})
	t.Run("skill", func(t *testing.T) {
		machinePath, ok := converter.StorePathToMachinePath(layout.Skill("alpha-skill"))
		require.True(t, ok)
		require.Equal(t, "global/skills/alpha-skill/SKILL.md", machinePath)
	})
	t.Run("agent", func(t *testing.T) {
		machinePath, ok := converter.StorePathToMachinePath(layout.Agent("helper.md"))
		require.True(t, ok)
		require.Equal(t, "global/agents/helper.md", machinePath)
	})
	t.Run("note", func(t *testing.T) {
		machinePath, ok := converter.StorePathToMachinePath(layout.Note("alpha-project", "fact.md"))
		require.True(t, ok)
		require.Equal(t, machinelayout.Note("alpha-project", "fact.md"), machinePath)
	})
	t.Run("topic", func(t *testing.T) {
		machinePath, ok := converter.StorePathToMachinePath(layout.Topic("alpha-topic"))
		require.True(t, ok)
		require.Equal(t, "topics/alpha-topic.md", machinePath)
	})
	t.Run("archived note has no machine path", func(t *testing.T) {
		_, ok := converter.StorePathToMachinePath(layout.ArchivedNote("alpha-project", "fact.md"))
		require.False(t, ok)
	})
	t.Run("empty registry has no machine path for a tool kind", func(t *testing.T) {
		empty := machinestore.New(tooladapter.NewRegistry())
		_, ok := empty.StorePathToMachinePath(layout.Instructions())
		require.False(t, ok)
	})
}

func TestStoreEntriesToMachineFiles(t *testing.T) {
	converter := machinestore.New(supported.Registry())

	t.Run("no entries gives empty non-nil results", func(t *testing.T) {
		rendered := converter.StoreEntriesToMachineFiles(nil)
		require.NotNil(t, rendered.Files)
		require.NotNil(t, rendered.Skipped)
		require.Empty(t, rendered.Files)
		require.Empty(t, rendered.Skipped)
	})
	t.Run("plain entry bytes unchanged", func(t *testing.T) {
		content := []byte("---\npaths: x\n---\nbody")
		rendered := converter.StoreEntriesToMachineFiles([]tooladapter.Entry{{Path: layout.PlainFile("scripts", "bin/run.sh"), Content: content}})
		require.Equal(t, []tooladapter.File{{Path: "roots/scripts/bin/run.sh", Content: content}}, rendered.Files)
		require.Empty(t, rendered.Skipped)
	})
	t.Run("archived note is silently ignored", func(t *testing.T) {
		rendered := converter.StoreEntriesToMachineFiles([]tooladapter.Entry{{Path: layout.ArchivedNote("alpha-project", "fact.md"), Content: []byte("x")}})
		require.Empty(t, rendered.Files)
		require.Empty(t, rendered.Skipped)
	})
	t.Run("one malformed entry does not lose the others", func(t *testing.T) {
		rendered := converter.StoreEntriesToMachineFiles([]tooladapter.Entry{
			{Path: layout.Rule("good.md"), Content: []byte("body\n")},
			{Path: layout.Rule("bad.md"), Content: []byte("---\ntype: a\n  more\n---\nbody\n")},
			{Path: layout.Instructions(), Content: []byte("# Alpha\n")},
		})
		require.Equal(t, []tooladapter.File{
			{Path: "global/CLAUDE.md", Content: []byte("# Alpha\n")},
			{Path: "global/rules/good.md", Content: []byte("body\n")},
		}, rendered.Files)
		require.Equal(t, []machinestore.Skipped{{Path: layout.Rule("bad.md"), Reason: "unconvertible"}}, rendered.Skipped)
	})
	t.Run("notes index derived once per project", func(t *testing.T) {
		rendered := converter.StoreEntriesToMachineFiles([]tooladapter.Entry{
			{Path: layout.Note("alpha-project", "one.md"), Content: []byte("one\n")},
			{Path: layout.Note("alpha-project", "two.md"), Content: []byte("two\n")},
		})
		paths := make([]string, 0, len(rendered.Files))
		for _, file := range rendered.Files {
			paths = append(paths, file.Path)
		}
		require.Equal(t, []string{
			machinelayout.NotesIndex("alpha-project"),
			machinelayout.Note("alpha-project", "one.md"),
			machinelayout.Note("alpha-project", "two.md"),
		}, paths)
		require.Empty(t, rendered.Skipped)
	})
	t.Run("notes index names both notes of a project", func(t *testing.T) {
		rendered := converter.StoreEntriesToMachineFiles([]tooladapter.Entry{
			{Path: layout.Note("alpha-project", "one.md"), Content: []byte("one\n")},
			{Path: layout.Note("alpha-project", "two.md"), Content: []byte("two\n")},
		})
		require.Equal(t, machinelayout.NotesIndex("alpha-project"), rendered.Files[0].Path)
		require.Contains(t, string(rendered.Files[0].Content), "\n- one.md, two.md\n")
		require.Empty(t, rendered.Skipped)
	})
	t.Run("unconvertible note is skipped and not indexed", func(t *testing.T) {
		rendered := converter.StoreEntriesToMachineFiles([]tooladapter.Entry{
			{Path: layout.Note("alpha-project", "good.md"), Content: []byte("good\n")},
			{Path: layout.Note("alpha-project", "bad.md"), Content: []byte("---\ntype: a\n  more\n---\nbody\n")},
		})
		require.Equal(t, []machinestore.Skipped{{Path: layout.Note("alpha-project", "bad.md"), Reason: "unconvertible"}}, rendered.Skipped)
		require.Equal(t, machinelayout.NotesIndex("alpha-project"), rendered.Files[0].Path)
		require.Contains(t, string(rendered.Files[0].Content), "good.md")
		require.NotContains(t, string(rendered.Files[0].Content), "bad.md")
	})
	t.Run("conflicting duplicates keep the first", func(t *testing.T) {
		conflicting := machinestore.New(tooladapter.NewRegistry(claude.New(), secondAdapter{
			conflictingFile: tooladapter.File{Path: "global/CLAUDE.md", Content: []byte("different\n")},
		}))
		rendered := conflicting.StoreEntriesToMachineFiles([]tooladapter.Entry{{Path: layout.Instructions(), Content: []byte("# Alpha\n")}})
		require.Equal(t, []tooladapter.File{{Path: "global/CLAUDE.md", Content: []byte("# Alpha\n")}}, rendered.Files)
		require.Equal(t, []machinestore.Skipped{{Path: "global/CLAUDE.md", Reason: "conflicting"}}, rendered.Skipped)
	})
	t.Run("identical duplicates are kept once without a skip", func(t *testing.T) {
		duplicated := machinestore.New(tooladapter.NewRegistry(claude.New(), secondAdapter{
			conflictingFile: tooladapter.File{Path: "global/CLAUDE.md", Content: []byte("# Alpha\n")},
		}))
		rendered := duplicated.StoreEntriesToMachineFiles([]tooladapter.Entry{{Path: layout.Instructions(), Content: []byte("# Alpha\n")}})
		require.Len(t, rendered.Files, 1)
		require.Empty(t, rendered.Skipped)
	})
	t.Run("files and skipped are sorted by path", func(t *testing.T) {
		rendered := converter.StoreEntriesToMachineFiles([]tooladapter.Entry{
			{Path: layout.Rule("zeta.md"), Content: []byte("z\n")},
			{Path: layout.PlainFile("scripts", "a.sh"), Content: []byte("a")},
			{Path: layout.Rule("beta-bad.md"), Content: []byte("---\ntype: a\n  more\n---\nbody\n")},
			{Path: layout.Rule("alpha-bad.md"), Content: []byte("---\ntype: a\n  more\n---\nbody\n")},
			{Path: layout.Agent("helper.md"), Content: []byte("h\n")},
		})
		require.Equal(t, []string{"global/agents/helper.md", "global/rules/zeta.md", "roots/scripts/a.sh"}, []string{
			rendered.Files[0].Path, rendered.Files[1].Path, rendered.Files[2].Path,
		})
		require.Equal(t, []machinestore.Skipped{
			{Path: layout.Rule("alpha-bad.md"), Reason: "unconvertible"},
			{Path: layout.Rule("beta-bad.md"), Reason: "unconvertible"},
		}, rendered.Skipped)
	})
}

func TestRoundTrip(t *testing.T) {
	converter := machinestore.New(supported.Registry())
	client := clientWithPlainRoot()

	t.Run("claude root file", func(t *testing.T) {
		content := []byte("body\n")
		entries, err := converter.MachineFileToStoreEntries(client, "global/rules/go.md", content)
		require.NoError(t, err)
		rendered := converter.StoreEntriesToMachineFiles(entries)
		require.Equal(t, []tooladapter.File{{Path: "global/rules/go.md", Content: content}}, rendered.Files)
	})
	t.Run("plain root file", func(t *testing.T) {
		content := []byte{0x00, 0x01, 0xff, '\n'}
		entries, err := converter.MachineFileToStoreEntries(client, "roots/scripts/bin/run.sh", content)
		require.NoError(t, err)
		rendered := converter.StoreEntriesToMachineFiles(entries)
		require.Equal(t, []tooladapter.File{{Path: "roots/scripts/bin/run.sh", Content: content}}, rendered.Files)
	})
}

func TestReservesNoteFile(t *testing.T) {
	t.Run("delegates to the registry", func(t *testing.T) {
		converter := machinestore.New(tooladapter.NewRegistry(secondAdapter{}))
		require.True(t, converter.ReservesNoteFile("RESERVED.md"))
		require.False(t, converter.ReservesNoteFile("fact.md"))
	})
	t.Run("claude reserves the notes index name", func(t *testing.T) {
		converter := machinestore.New(supported.Registry())
		require.True(t, converter.ReservesNoteFile(machinelayout.NotesIndexName()))
	})
}

func TestNormalize(t *testing.T) {
	converter := machinestore.New(supported.Registry())

	t.Run("old note shape is converted", func(t *testing.T) {
		path := layout.Note("alpha-project", "a.md")
		old := "---\ntype: user\nextra:\n  claude:\n    metadata:\n      type: user\n      modified: 2026-12-15T15:58:33.482Z\n---\nbody\n"
		got, ok := converter.Normalize(tooladapter.Entry{Path: path, Content: []byte(old)})
		require.True(t, ok)
		require.Equal(t, path, got.Path)
		require.Equal(t, "---\ntype: user\nupdated: 2026-12-15T15:58:33.482Z\n---\nbody\n", string(got.Content))
	})
	t.Run("entry with no machine file", func(t *testing.T) {
		_, ok := converter.Normalize(tooladapter.Entry{Path: layout.ArchivedNote("alpha-project", "a.md"), Content: []byte("x")})
		require.False(t, ok)
	})
	t.Run("unconvertible entry", func(t *testing.T) {
		_, ok := converter.Normalize(tooladapter.Entry{Path: layout.Note("alpha-project", "a.md"), Content: []byte("---\ntype: a\n  more\n---\n")})
		require.False(t, ok)
	})
}
