package dream

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/storelinks"
	"claude-memory-sync/internal/topics"
)

var applyTime = time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC)

func readFile(t *testing.T, workDir, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(rel)))
	require.NoError(t, err)
	return string(data)
}

func opts(workDir string) ApplyOptions {
	return ApplyOptions{WorkDir: workDir, Project: "HOME-dev-app", RunID: "run-1", Now: applyTime}
}

func TestApply(t *testing.T) {
	memory := layout.NotesDir("HOME-dev-app") + "/"

	t.Run("merge", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, memory+"keep.md", entryContent("keep", "project", "old"))
		writeFile(t, workDir, memory+"a.md", entryContent("alpha-name", "project", "a"))
		writeFile(t, workDir, memory+"b.md", entryContent("b", "project", "b"))
		writeFile(t, workDir, memory+"c.md", entryContent("c", "project", "see [[alpha-name]] and [[b]] and [[keep]] and [[other]]"))
		writeFile(t, workDir, memory+"d.md", entryContent("d", "project", "see [[a]]"))
		writeFile(t, workDir, memory+"e.md", entryContent("e", "project", "no links"))
		content := entryContent("merged-name", "project", "merged")

		applied, err := Apply(opts(workDir), Change{Kind: KindMerge, File: "keep.md", From: []string{"a.md", "b.md"}, Content: []byte(content)})

		require.NoError(t, err)
		assert.Equal(t, changes.KindMerged, applied.Kind)
		assert.Equal(t, "duplicate", applied.Reason)
		assert.Equal(t, "merged a.md, b.md into keep.md in HOME-dev-app", applied.Summary)
		assert.Equal(t, []string{memory + "a.md", memory + "b.md", memory + "c.md", memory + "d.md", memory + "keep.md"}, applied.Paths)
		assert.Equal(t, content, readFile(t, workDir, memory+"keep.md"))
		assert.NoFileExists(t, filepath.Join(workDir, memory, "a.md"))
		assert.NoFileExists(t, filepath.Join(workDir, memory, "b.md"))
		assert.Contains(t, readFile(t, workDir, memory+"c.md"), "see [[keep]] and [[keep]] and [[keep]] and [[other]]")
		assert.Contains(t, readFile(t, workDir, memory+"d.md"), "see [[keep]]")
		assert.Equal(t, entryContent("e", "project", "no links"), readFile(t, workDir, memory+"e.md"))
	})

	t.Run("merge into", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, memory+"x.md", entryContent("x", "project", "app side"))
		writeFile(t, workDir, layout.Note("HOME-dev-lib", "x.md"), entryContent("x", "project", "lib side"))
		content := entryContent("x", "project", "both sides")

		applied, err := Apply(opts(workDir), Change{Kind: KindMergeInto, File: "x.md", Target: "HOME-dev-lib", Content: []byte(content)})

		require.NoError(t, err)
		assert.Equal(t, changes.KindMerged, applied.Kind)
		assert.Equal(t, "duplicate", applied.Reason)
		assert.Equal(t, "merged x.md from HOME-dev-app into HOME-dev-lib", applied.Summary)
		assert.Equal(t, []string{
			memory + "x.md",
			layout.Note("HOME-dev-lib", "x.md"),
		}, applied.Paths)
		assert.Equal(t, content, readFile(t, workDir, layout.Note("HOME-dev-lib", "x.md")))
		assert.NoFileExists(t, filepath.Join(workDir, memory, "x.md"))
	})

	t.Run("merge updates a note of another project", func(t *testing.T) {
		workDir := t.TempDir()
		lib := layout.Note("HOME-dev-lib", "l.md")
		writeFile(t, workDir, memory+"keep.md", entryContent("keep", "project", "old"))
		writeFile(t, workDir, memory+"a.md", entryContent("a", "project", "a"))
		writeFile(t, workDir, lib, entryContent("l", "project", "see [[a]]"))

		applied, err := Apply(opts(workDir), Change{Kind: KindMerge, File: "keep.md", From: []string{"a.md"}, Content: []byte(entryContent("keep", "project", "merged"))})

		require.NoError(t, err)
		assert.Equal(t, []string{memory + "a.md", memory + "keep.md", lib}, applied.Paths)
		assert.Contains(t, readFile(t, workDir, lib), "see [[keep]]")
	})

	t.Run("merge into updates links in both projects", func(t *testing.T) {
		workDir := t.TempDir()
		lib := layout.Note("HOME-dev-lib", "l.md")
		writeFile(t, workDir, memory+"x.md", entryContent("source-name", "project", "app side"))
		writeFile(t, workDir, memory+"c.md", entryContent("c", "project", "see [[source-name]]"))
		writeFile(t, workDir, layout.Note("HOME-dev-lib", "x.md"), entryContent("merged-name", "project", "lib side"))
		writeFile(t, workDir, lib, entryContent("l", "project", "see [[source-name]]"))

		applied, err := Apply(opts(workDir), Change{Kind: KindMergeInto, File: "x.md", Target: "HOME-dev-lib", Content: []byte(entryContent("merged-name", "project", "both"))})

		require.NoError(t, err)
		assert.Equal(t, []string{memory + "c.md", memory + "x.md", lib, layout.Note("HOME-dev-lib", "x.md")}, applied.Paths)
		assert.Contains(t, readFile(t, workDir, memory+"c.md"), "see [[x]]")
		assert.Contains(t, readFile(t, workDir, lib), "see [[x]]")
	})

	t.Run("merge into follows the changed name of the overwritten entry", func(t *testing.T) {
		workDir := t.TempDir()
		lib := layout.Note("HOME-dev-lib", "l.md")
		writeFile(t, workDir, memory+"x.md", entryContent("x", "project", "app side"))
		writeFile(t, workDir, layout.Note("HOME-dev-lib", "x.md"), entryContent("lib-name", "project", "lib side"))
		writeFile(t, workDir, lib, entryContent("l", "project", "see [[lib-name]]"))

		applied, err := Apply(opts(workDir), Change{Kind: KindMergeInto, File: "x.md", Target: "HOME-dev-lib", Content: []byte(entryContent("merged-name", "project", "both"))})

		require.NoError(t, err)
		assert.Contains(t, applied.Paths, lib)
		assert.Contains(t, readFile(t, workDir, lib), "see [[x]]")
		assert.Equal(t, []storelinks.Replacement{
			{Project: "HOME-dev-app", Names: []string{"x"}, Target: layout.Note("HOME-dev-lib", "x.md")},
			{Project: "HOME-dev-lib", Names: []string{"x", "lib-name"}, Target: layout.Note("HOME-dev-lib", "x.md")},
		}, applied.Replaced)
	})

	t.Run("earlier replacements reach merged content", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, memory+"keep.md", entryContent("keep", "project", "old"))
		writeFile(t, workDir, memory+"a.md", entryContent("a", "project", "a"))
		writeFile(t, workDir, memory+"b.md", entryContent("b", "project", "b"))
		options := opts(workDir)
		options.Earlier = []storelinks.Replacement{{Project: "HOME-dev-app", Names: []string{"gone"}, Target: memory + "b.md"}}

		applied, err := Apply(options, Change{Kind: KindMerge, File: "keep.md", From: []string{"a.md"}, Content: []byte(entryContent("keep", "project", "see [[gone]]"))})

		require.NoError(t, err)
		assert.Contains(t, readFile(t, workDir, memory+"keep.md"), "see [[b]]")
		assert.Equal(t, []storelinks.Replacement{{Project: "HOME-dev-app", Names: []string{"keep", "a"}, Target: memory + "keep.md"}}, applied.Replaced)
	})

	t.Run("merge falls back to the file stem", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, memory+"a.md", entryContent("a", "project", "a"))
		writeFile(t, workDir, memory+"c.md", entryContent("c", "project", "see [[a]]"))
		content := "---\ndescription: d\ntype: project\n---\nbody\n"

		_, err := Apply(opts(workDir), Change{Kind: KindMerge, File: "keep.md", From: []string{"a.md"}, Content: []byte(content)})

		require.NoError(t, err)
		assert.Contains(t, readFile(t, workDir, memory+"c.md"), "see [[keep]]")
	})

	t.Run("merge of a missing source fails", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, memory+"keep.md", entryContent("keep", "project", "old"))

		_, err := Apply(opts(workDir), Change{Kind: KindMerge, File: "keep.md", From: []string{"ghost.md"}, Content: validMergeContent()})

		require.Error(t, err)
	})

	t.Run("move", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, memory+"x.md", entryContent("x", "project", "x"))
		writeFile(t, workDir, memory+"y.md", entryContent("y", "project", "y"))

		applied, err := Apply(opts(workDir), Change{Kind: KindMove, File: "x.md", Target: "HOME-dev-lib"})

		require.NoError(t, err)
		lib := layout.NotesDir("HOME-dev-lib") + "/"
		assert.Equal(t, changes.KindMoved, applied.Kind)
		assert.Equal(t, "misfiled", applied.Reason)
		assert.Equal(t, "moved x.md from HOME-dev-app to HOME-dev-lib", applied.Summary)
		assert.Equal(t, []string{memory + "x.md", lib + "x.md"}, applied.Paths)
		assert.NoFileExists(t, filepath.Join(workDir, memory, "x.md"))
	})

	t.Run("move of a missing entry fails", func(t *testing.T) {
		_, err := Apply(opts(t.TempDir()), Change{Kind: KindMove, File: "x.md", Target: "HOME-dev-lib"})

		require.Error(t, err)
	})

	t.Run("archive superseded", func(t *testing.T) {
		workDir := t.TempDir()
		old := entryContent("old-name", "project", "old")
		writeFile(t, workDir, memory+"old.md", old)
		writeFile(t, workDir, memory+"new.md", entryContent("new-name", "project", "new"))
		writeFile(t, workDir, memory+"c.md", entryContent("c", "project", "see [[old-name]] and [[old]]"))

		applied, err := Apply(opts(workDir), Change{Kind: KindArchive, File: "old.md", Reason: archive.ReasonSuperseded, Ref: "new.md"})

		require.NoError(t, err)
		assert.Equal(t, changes.KindArchived, applied.Kind)
		assert.Equal(t, "superseded", applied.Reason)
		assert.Equal(t, "archived old.md in HOME-dev-app: superseded (new.md)", applied.Summary)
		assert.Equal(t, []string{layout.ArchivedNote("HOME-dev-app", "old.md"), memory + "c.md", memory + "old.md"}, applied.Paths)
		assert.Contains(t, readFile(t, workDir, memory+"c.md"), "see [[new]] and [[new]]")
		assert.NoFileExists(t, filepath.Join(workDir, memory, "old.md"))
		archived := readFile(t, workDir, layout.ArchivedNote("HOME-dev-app", "old.md"))
		assert.Contains(t, archived, "reason: superseded\ndetail: new.md\nrun: run-1\nat: 2026-12-07T03:00:00Z\n")
		known, err := archive.Known(workDir, "HOME-dev-app", "old.md", func(_ archive.Record, archived []byte) bool { return bytes.Equal(archived, []byte(old)) })
		require.NoError(t, err)
		assert.True(t, known)
	})

	t.Run("archive unused", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, memory+"old.md", entryContent("old", "project", "old"))
		writeFile(t, workDir, memory+"c.md", entryContent("c", "project", "see [[old]]"))

		applied, err := Apply(opts(workDir), Change{Kind: KindArchive, File: "old.md", Reason: archive.ReasonUnused})

		require.NoError(t, err)
		assert.Equal(t, "unused", applied.Reason)
		assert.Equal(t, "archived old.md in HOME-dev-app: unused", applied.Summary)
		assert.Equal(t, []string{layout.ArchivedNote("HOME-dev-app", "old.md"), memory + "c.md", memory + "old.md"}, applied.Paths)
		assert.Contains(t, readFile(t, workDir, memory+"c.md"), "see old")
		assert.NotContains(t, readFile(t, workDir, memory+"c.md"), "[[old]]")
	})

	t.Run("archive of a missing entry is not found", func(t *testing.T) {
		_, err := Apply(opts(t.TempDir()), Change{Kind: KindArchive, File: "old.md", Reason: archive.ReasonExpired})

		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("unknown kind", func(t *testing.T) {
		_, err := Apply(opts(t.TempDir()), Change{Kind: "explode", File: "a.md"})

		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func writeTopic(t *testing.T, workDir string, entries ...string) {
	t.Helper()
	topic := topics.Topic{Slug: "tooling", Description: "Tooling", Entries: entries}
	var view topics.View
	for _, entry := range entries {
		view.Notes = append(view.Notes, topics.Ref{Target: entry})
	}
	writeFile(t, workDir, topics.Path("tooling"), string(topic.Render(view)))
}

func TestApplyTopics(t *testing.T) {
	memory := layout.NotesDir("HOME-dev-app") + "/"
	lib := layout.NotesDir("HOME-dev-lib") + "/"

	t.Run("merge", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, memory+"keep.md", entryContent("keep", "project", "old"))
		writeFile(t, workDir, memory+"a.md", entryContent("a", "project", "a"))
		writeTopic(t, workDir, memory+"a.md")

		applied, err := Apply(opts(workDir), Change{Kind: KindMerge, File: "keep.md", From: []string{"a.md"}, Content: []byte(entryContent("keep", "project", "merged"))})

		require.NoError(t, err)
		assert.Contains(t, applied.Paths, layout.Topic("tooling"))
		topic := readFile(t, workDir, layout.Topic("tooling"))
		assert.Contains(t, topic, memory+"keep.md")
		assert.NotContains(t, topic, memory+"a.md")
	})

	t.Run("merge into", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, memory+"x.md", entryContent("x", "project", "app side"))
		writeFile(t, workDir, lib+"x.md", entryContent("x", "project", "lib side"))
		writeTopic(t, workDir, memory+"x.md")

		applied, err := Apply(opts(workDir), Change{Kind: KindMergeInto, File: "x.md", Target: "HOME-dev-lib", Content: []byte(entryContent("x", "project", "both"))})

		require.NoError(t, err)
		assert.Contains(t, applied.Paths, layout.Topic("tooling"))
		topic := readFile(t, workDir, layout.Topic("tooling"))
		assert.Contains(t, topic, lib+"x.md")
		assert.NotContains(t, topic, memory+"x.md")
	})

	t.Run("move", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, memory+"x.md", entryContent("x", "project", "x"))
		writeTopic(t, workDir, memory+"x.md")

		applied, err := Apply(opts(workDir), Change{Kind: KindMove, File: "x.md", Target: "HOME-dev-lib"})

		require.NoError(t, err)
		assert.Contains(t, applied.Paths, layout.Topic("tooling"))
		topic := readFile(t, workDir, layout.Topic("tooling"))
		assert.Contains(t, topic, lib+"x.md")
		assert.NotContains(t, topic, memory+"x.md")
	})

	t.Run("archive superseded", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, memory+"old.md", entryContent("old", "project", "old"))
		writeFile(t, workDir, memory+"new.md", entryContent("new", "project", "new"))
		writeTopic(t, workDir, memory+"old.md")

		applied, err := Apply(opts(workDir), Change{Kind: KindArchive, File: "old.md", Reason: archive.ReasonSuperseded, Ref: "new.md"})

		require.NoError(t, err)
		assert.Contains(t, applied.Paths, layout.Topic("tooling"))
		topic := readFile(t, workDir, layout.Topic("tooling"))
		assert.Contains(t, topic, memory+"new.md")
		assert.NotContains(t, topic, memory+"old.md")
	})

	t.Run("archive unused removes the member", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, memory+"old.md", entryContent("old", "project", "old"))
		writeFile(t, workDir, memory+"keep.md", entryContent("keep", "project", "keep"))
		writeTopic(t, workDir, memory+"old.md", memory+"keep.md")

		applied, err := Apply(opts(workDir), Change{Kind: KindArchive, File: "old.md", Reason: archive.ReasonUnused})

		require.NoError(t, err)
		assert.Contains(t, applied.Paths, layout.Topic("tooling"))
		topic := readFile(t, workDir, layout.Topic("tooling"))
		assert.Contains(t, topic, memory+"keep.md")
		assert.NotContains(t, topic, memory+"old.md")
	})

	t.Run("archive lifted removes the member", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, memory+"old.md", entryContent("old", "project", "old"))
		writeFile(t, workDir, memory+"keep.md", entryContent("keep", "project", "keep"))
		writeTopic(t, workDir, memory+"old.md", memory+"keep.md")

		applied, err := Apply(opts(workDir), Change{Kind: KindArchive, File: "old.md", Reason: archive.ReasonLifted, Ref: layout.Rule("r.md")})

		require.NoError(t, err)
		assert.Contains(t, applied.Paths, layout.Topic("tooling"))
		assert.NotContains(t, readFile(t, workDir, layout.Topic("tooling")), memory+"old.md")
	})

	t.Run("rewrite leaves topics alone", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, memory+"x.md", entryContent("x", "project", "x"))
		writeTopic(t, workDir, memory+"x.md")

		applied, err := Apply(opts(workDir), Change{Kind: KindRewrite, File: "x.md", Content: []byte(entryContent("x", "project", "new"))})

		require.NoError(t, err)
		assert.NotContains(t, applied.Paths, layout.Topic("tooling"))
	})
}

func TestApplyRewrite(t *testing.T) {
	memory := layout.NotesDir("HOME-dev-app") + "/"

	t.Run("content replaced and index stubbed", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, memory+"a.md", entryContent("a", "project", "old"))
		writeFile(t, workDir, memory+"b.md", entryContent("b", "project", "see [[a]]"))
		content := entryContent("a", "project", "new")

		applied, err := Apply(opts(workDir), Change{Kind: KindRewrite, File: "a.md", Content: []byte(content)})

		require.NoError(t, err)
		assert.Equal(t, changes.KindRewritten, applied.Kind)
		assert.Equal(t, "unclear", applied.Reason)
		assert.Equal(t, "rewrote a.md in HOME-dev-app", applied.Summary)
		assert.Equal(t, []string{memory + "a.md"}, applied.Paths)
		assert.Equal(t, content, readFile(t, workDir, memory+"a.md"))
		assert.Equal(t, entryContent("b", "project", "see [[a]]"), readFile(t, workDir, memory+"b.md"))
	})

	t.Run("links follow a renamed entry", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, memory+"a.md", entryContent("old-name", "project", "old"))
		writeFile(t, workDir, memory+"b.md", entryContent("b", "project", "see [[old-name]] and [[a]]"))
		writeFile(t, workDir, memory+"c.md", entryContent("c", "project", "no links"))

		applied, err := Apply(opts(workDir), Change{Kind: KindRewrite, File: "a.md", Content: []byte(entryContent("new-name", "project", "new"))})

		require.NoError(t, err)
		assert.Equal(t, []string{memory + "a.md", memory + "b.md"}, applied.Paths)
		assert.Contains(t, readFile(t, workDir, memory+"b.md"), "see [[a]] and [[a]]")
		assert.Equal(t, entryContent("c", "project", "no links"), readFile(t, workDir, memory+"c.md"))
	})

	t.Run("missing entry fails", func(t *testing.T) {
		_, err := Apply(opts(t.TempDir()), Change{Kind: KindRewrite, File: "ghost.md", Content: validMergeContent()})

		require.Error(t, err)
	})
}
