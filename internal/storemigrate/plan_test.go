package storemigrate_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/storemigrate"
)

func moveTo(t *testing.T, plan storemigrate.Plan, to string) storemigrate.Move {
	t.Helper()
	index := slices.IndexFunc(plan.Moves, func(m storemigrate.Move) bool { return m.To == to })
	require.GreaterOrEqual(t, index, 0, "no move to %s", to)
	return plan.Moves[index]
}

func TestNeedsMigration(t *testing.T) {
	t.Run("shared folder is legacy", func(t *testing.T) {
		require.True(t, storemigrate.NeedsMigration([]string{"sync.yaml", "global/CLAUDE.md"}))
	})
	t.Run("projects folder is legacy", func(t *testing.T) {
		require.True(t, storemigrate.NeedsMigration([]string{"projects/alpha-project/memory/a.md"}))
	})
	t.Run("topics folder is legacy", func(t *testing.T) {
		require.True(t, storemigrate.NeedsMigration([]string{"topics/INDEX.md"}))
	})
	t.Run("plain root folder is legacy", func(t *testing.T) {
		require.True(t, storemigrate.NeedsMigration([]string{"roots/scripts/run.sh"}))
	})
	t.Run("old archive folder is legacy", func(t *testing.T) {
		require.True(t, storemigrate.NeedsMigration([]string{"archive/projects/alpha-project/memory/a.md"}))
	})
	t.Run("new layout is not legacy", func(t *testing.T) {
		require.False(t, storemigrate.NeedsMigration([]string{
			layout.Instructions(), layout.Note("alpha-project", "a.md"), layout.PlainFile("scripts", "run.sh"), layout.ListsFile(),
		}))
	})
	t.Run("no paths", func(t *testing.T) {
		require.False(t, storemigrate.NeedsMigration(nil))
	})
}

func TestPlanTree(t *testing.T) {
	plan, err := storemigrate.PlanTree(bytesOf(legacyFiles()), newConverter())
	require.NoError(t, err)

	t.Run("instructions move", func(t *testing.T) {
		move := moveTo(t, plan, layout.Instructions())
		require.Equal(t, "global/CLAUDE.md", move.From)
		require.Equal(t, "# Alpha instructions\n", string(move.Content))
	})
	t.Run("rule paths become applies_to", func(t *testing.T) {
		content := string(moveTo(t, plan, layout.Rule("go.md")).Content)
		require.Contains(t, content, "applies_to:")
		require.NotContains(t, content, "paths:")
	})
	t.Run("skill and extra file move", func(t *testing.T) {
		require.Equal(t, "global/skills/deploy/SKILL.md", moveTo(t, plan, layout.Skill("deploy")).From)
		require.Equal(t, "echo deploy\n", string(moveTo(t, plan, layout.SkillFile("deploy", "helper.sh")).Content))
	})
	t.Run("agent moves", func(t *testing.T) {
		require.Equal(t, "global/agents/reviewer.md", moveTo(t, plan, layout.Agent("reviewer.md")).From)
	})
	t.Run("note metadata becomes neutral type", func(t *testing.T) {
		content := string(moveTo(t, plan, layout.Note("alpha-project", "note-a.md")).Content)
		require.Contains(t, content, "\ntype: feedback\n")
		require.NotContains(t, content, "metadata:")
	})
	t.Run("notes index is dropped", func(t *testing.T) {
		require.Equal(t, []string{"projects/alpha-project/memory/MEMORY.md", "projects/beta-project/memory/MEMORY.md"}, plan.Dropped)
	})
	t.Run("topic links point at store notes", func(t *testing.T) {
		content := string(moveTo(t, plan, layout.Topic("alpha-topic")).Content)
		require.Contains(t, content, "[["+layout.Note("alpha-project", "note-a.md")+"]]")
		require.Contains(t, content, "\ntype: topic\n")
	})
	t.Run("topics index moves", func(t *testing.T) {
		require.Equal(t, "topics/INDEX.md", moveTo(t, plan, layout.TopicsIndex()).From)
	})
	t.Run("plain root file keeps its bytes", func(t *testing.T) {
		move := moveTo(t, plan, layout.PlainFile("scripts", "run.sh"))
		require.Equal(t, "roots/scripts/run.sh", move.From)
		require.Equal(t, "echo alpha\n", string(move.Content))
	})
	t.Run("archive keeps header and hashes converted body", func(t *testing.T) {
		move := moveTo(t, plan, layout.ArchivedNote("alpha-project", "old.md"))
		body, err := archive.Body(move.Content)
		require.NoError(t, err)
		require.NotEqual(t, archivedBody, string(body))
		require.Contains(t, string(body), "\ntype: project\n")
		require.True(t, strings.HasPrefix(string(move.Content), "<!-- archived\nreason: expired\ndetail: stale\nrun: run-1\nat: 2026-12-06T03:00:00Z\nsha256: "))

		workDir := t.TempDir()
		target := filepath.Join(workDir, filepath.FromSlash(layout.ArchivedNote("alpha-project", "old.md")))
		require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o750))
		require.NoError(t, os.WriteFile(target, move.Content, 0o600))
		known, err := archive.Known(workDir, "alpha-project", "old.md", func(_ archive.Record, archived []byte) bool { return bytes.Equal(archived, body) })
		require.NoError(t, err)
		require.True(t, known)
	})
	t.Run("archive without header moves unchanged", func(t *testing.T) {
		files := bytesOf(map[string]string{"archive/projects/alpha-project/memory/old.md": "no header\n"})
		unchanged, err := storemigrate.PlanTree(files, newConverter())
		require.NoError(t, err)
		require.Equal(t, "no header\n", string(moveTo(t, unchanged, layout.ArchivedNote("alpha-project", "old.md")).Content))
	})
	t.Run("archive detail naming a machine path becomes the store path", func(t *testing.T) {
		move := archivedMove(t, "global/rules/go.md")
		require.Contains(t, string(move.Content), "\ndetail: "+layout.Rule("go.md")+"\n")
		require.True(t, strings.HasPrefix(string(move.Content), "<!-- archived\nreason: lifted\n"))
		require.Contains(t, string(move.Content), "\nrun: run-1\nat: 2026-12-06T03:00:00Z\nsha256: ")
		_, err := archive.Body(move.Content)
		require.NoError(t, err)
	})
	t.Run("archive detail naming a note file stays", func(t *testing.T) {
		require.Contains(t, string(archivedMove(t, "new.md").Content), "\ndetail: new.md\n")
	})
	t.Run("archive detail with free text stays", func(t *testing.T) {
		require.Contains(t, string(archivedMove(t, "no longer true").Content), "\ndetail: no longer true\n")
	})
	t.Run("archive detail that no adapter places stays", func(t *testing.T) {
		require.Contains(t, string(archivedMove(t, "global/unknown/x.md").Content), "\ndetail: global/unknown/x.md\n")
	})
	t.Run("archive detail empty stays", func(t *testing.T) {
		require.Contains(t, string(archivedMove(t, "").Content), "\ndetail: \n")
	})
	t.Run("migrated archive with an old detail path is not pending", func(t *testing.T) {
		content := "<!-- archived\nreason: lifted\ndetail: global/rules/go.md\nrun: run-1\nat: 2026-12-06T03:00:00Z\nsha256: abc\n-->\nbody\n"
		files := bytesOf(map[string]string{layout.ArchivedNote("alpha-project", "old.md"): content})
		migrated, err := storemigrate.PlanTree(files, newConverter())
		require.NoError(t, err)
		require.False(t, migrated.Pending())
	})
	t.Run("unplaceable files stay unplaced", func(t *testing.T) {
		files := bytesOf(map[string]string{
			"global/commands/x.md":          "command\n",
			"global/skills/deploy/skill.md": "collides\n",
			"topics/sub/page.md":            "deep\n",
		})
		unplaced, err := storemigrate.PlanTree(files, newConverter())
		require.NoError(t, err)
		require.Empty(t, unplaced.Moves)
		require.Equal(t, []string{"global/commands/x.md", "global/skills/deploy/skill.md", "topics/sub/page.md"}, unplaced.Unplaced)
	})
	t.Run("lists file is kept", func(t *testing.T) {
		require.Equal(t, []string{"sync.yaml"}, plan.Kept)
	})
	t.Run("moves are sorted by source path", func(t *testing.T) {
		froms := make([]string, 0, len(plan.Moves))
		for _, move := range plan.Moves {
			froms = append(froms, move.From)
		}
		require.True(t, slices.IsSorted(froms))
		require.Len(t, plan.Moves, migrationTrees)
	})
	t.Run("two files for one target conflict", func(t *testing.T) {
		files := bytesOf(map[string]string{"global/CLAUDE.md": "old\n", layout.Instructions(): "new\n"})
		_, err := storemigrate.PlanTree(files, newConverter())
		require.ErrorIs(t, err, storemigrate.ErrConflictingTargets)
	})
	t.Run("migrated tree plans only kept files", func(t *testing.T) {
		migrated := map[string][]byte{}
		for _, p := range append(slices.Clone(plan.Kept), plan.Unplaced...) {
			migrated[p] = []byte("kept")
		}
		for _, move := range plan.Moves {
			migrated[move.To] = move.Content
		}
		again, err := storemigrate.PlanTree(migrated, newConverter())
		require.NoError(t, err)
		require.Empty(t, again.Moves)
		require.Empty(t, again.Dropped)
		require.Equal(t, []string{"global/commands/x.md"}, again.Unplaced)
		require.Len(t, again.Kept, len(plan.Moves)+len(plan.Kept))
	})
}

func archivedMove(t *testing.T, detail string) storemigrate.Move {
	t.Helper()
	sum := sha256.Sum256([]byte(archivedBody))
	content := "<!-- archived\nreason: lifted\ndetail: " + detail + "\nrun: run-1\nat: 2026-12-06T03:00:00Z\nsha256: " +
		hex.EncodeToString(sum[:]) + "\n-->\n" + archivedBody
	files := bytesOf(map[string]string{"archive/projects/alpha-project/memory/old.md": content})
	plan, err := storemigrate.PlanTree(files, newConverter())
	require.NoError(t, err)
	return moveTo(t, plan, layout.ArchivedNote("alpha-project", "old.md"))
}
