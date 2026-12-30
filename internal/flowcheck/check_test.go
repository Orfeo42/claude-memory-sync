package flowcheck

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
)

const (
	checkProject = "HOME-made-up"
	checkNote    = "port.md"
	checkRef     = checkProject + "/" + checkNote
)

func checkFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	bare := filepath.Join(root, "bare.git")
	gittest.InitBareRepo(t, bare)
	gittest.CommitFiles(t, bare, files, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	work := filepath.Join(root, "work")
	gittest.RunGit(t, "", nil, "clone", bare, work)
	return work
}

func TestCheckCases(t *testing.T) {
	set := Set{Notes: []Note{{Project: checkProject, File: checkNote, Content: "Port  7001\nis used.\n"}}}
	files := map[string]string{
		layout.Note(checkProject, checkNote):        set.Notes[0].Content,
		layout.Rule("a.md"):                         "shared fact",
		layout.SkillFile("s", "extra.txt"):          "shared fact and skill extra is used",
		layout.Skill("s"):                           "skill body",
		layout.Agent("g.md"):                        "agent body",
		layout.Instructions():                       "instructions body",
		layout.Topic("t"):                           "only in topic",
		layout.ArchivedNote(checkProject, "old.md"): "only in archive",
		layout.PlainFile("root", "plain.md"):        "only in plain",
	}
	work := checkFixture(t, files)
	reasons := func(t *testing.T, c Case) []string {
		t.Helper()
		c.Name = "n"
		with := set
		with.Cases = []Case{c}
		failures, err := checkCases(t.Context(), with, work)
		require.NoError(t, err)
		return failures["n"]
	}

	t.Run("kept passes ignoring case and white space", func(t *testing.T) {
		assert.Empty(t, reasons(t, Case{Kept: []string{"PORT 7001 is\tused"}}))
	})

	t.Run("kept passes in every live kind", func(t *testing.T) {
		assert.Empty(t, reasons(t, Case{Kept: []string{"skill body", "skill extra", "agent body", "instructions body", "shared fact"}}))
	})

	t.Run("kept fails", func(t *testing.T) {
		assert.Equal(t, []string{`lost: "nowhere"`}, reasons(t, Case{Kept: []string{"nowhere"}}))
	})

	t.Run("once passes", func(t *testing.T) {
		assert.Empty(t, reasons(t, Case{Once: []string{"port 7001"}}))
	})

	t.Run("once fails when lost", func(t *testing.T) {
		assert.Equal(t, []string{`lost: "nowhere"`}, reasons(t, Case{Once: []string{"nowhere"}}))
	})

	t.Run("once fails when in two texts", func(t *testing.T) {
		assert.Equal(t,
			[]string{`in 2 texts: "shared fact" (knowledge/rules/a.md, knowledge/skills/s/extra.txt)`},
			reasons(t, Case{Once: []string{"shared fact"}}))
	})

	t.Run("at most once passes in no text", func(t *testing.T) {
		assert.Empty(t, reasons(t, Case{AtMostOnce: []string{"nowhere"}}))
	})

	t.Run("at most once passes in one text", func(t *testing.T) {
		assert.Empty(t, reasons(t, Case{AtMostOnce: []string{"port 7001"}}))
	})

	t.Run("at most once fails when in two texts", func(t *testing.T) {
		assert.Equal(t,
			[]string{`in 2 texts: "shared fact" (knowledge/rules/a.md, knowledge/skills/s/extra.txt)`},
			reasons(t, Case{AtMostOnce: []string{"shared fact"}}))
	})

	t.Run("gone passes for topic pages, archive and plain files", func(t *testing.T) {
		assert.Empty(t, reasons(t, Case{Gone: []string{"only in topic", "only in archive", "only in plain"}}))
	})

	t.Run("gone fails", func(t *testing.T) {
		assert.Equal(t, []string{`still there: "agent body" (knowledge/agents/g.md)`}, reasons(t, Case{Gone: []string{"agent body"}}))
	})

	t.Run("only in notes passes for a phrase in a note", func(t *testing.T) {
		assert.Empty(t, reasons(t, Case{OnlyInNotes: []string{"port 7001"}}))
	})

	t.Run("only in notes fails for a phrase in a skill", func(t *testing.T) {
		assert.Equal(t,
			[]string{`outside the notes: "skill body" (knowledge/skills/s/skill.md)`},
			reasons(t, Case{OnlyInNotes: []string{"skill body"}}))
	})

	t.Run("only in notes fails for a phrase in a rule", func(t *testing.T) {
		assert.Equal(t,
			[]string{`outside the notes: "shared fact" (knowledge/rules/a.md, knowledge/skills/s/extra.txt)`},
			reasons(t, Case{OnlyInNotes: []string{"shared fact"}}))
	})

	t.Run("only in notes fails for a phrase in a note and a skill", func(t *testing.T) {
		assert.Equal(t,
			[]string{`outside the notes: "is used" (knowledge/skills/s/extra.txt)`},
			reasons(t, Case{OnlyInNotes: []string{"is used"}}))
	})

	t.Run("only in notes passes for a phrase in no text", func(t *testing.T) {
		assert.Empty(t, reasons(t, Case{OnlyInNotes: []string{"nowhere"}}))
	})

	t.Run("unchanged passes", func(t *testing.T) {
		assert.Empty(t, reasons(t, Case{Unchanged: []string{checkRef}}))
	})

	t.Run("unchanged fails when changed", func(t *testing.T) {
		changed := Set{
			Notes: []Note{{Project: checkProject, File: checkNote, Content: "other"}},
			Cases: []Case{{Name: "n", Unchanged: []string{checkRef}}},
		}

		failures, err := checkCases(t.Context(), changed, work)

		require.NoError(t, err)
		assert.Equal(t, []string{"changed: " + checkRef}, failures["n"])
	})

	t.Run("unchanged fails when removed", func(t *testing.T) {
		assert.Equal(t, []string{"removed: " + checkProject + "/none.md"}, reasons(t, Case{Unchanged: []string{checkProject + "/none.md"}}))
	})

	t.Run("replaced passes when removed", func(t *testing.T) {
		assert.Empty(t, reasons(t, Case{Replaced: []string{checkProject + "/none.md"}}))
	})

	t.Run("replaced passes when changed", func(t *testing.T) {
		changed := Set{
			Notes: []Note{{Project: checkProject, File: checkNote, Content: "other"}},
			Cases: []Case{{Name: "n", Replaced: []string{checkRef}}},
		}

		failures, err := checkCases(t.Context(), changed, work)

		require.NoError(t, err)
		assert.Empty(t, failures["n"])
	})

	t.Run("replaced fails when untouched", func(t *testing.T) {
		assert.Equal(t, []string{"untouched: " + checkRef}, reasons(t, Case{Replaced: []string{checkRef}}))
	})
}
