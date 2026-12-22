package flows

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/runs"
)

const (
	unlinkHeaderLifted     = "<!-- archived\nreason: lifted\ndetail: knowledge/rules/x.md\nrun: run-0\nat: 2026-12-06T03:00:00Z\nsha256: abc\n-->\n"
	unlinkHeaderSuperseded = "<!-- archived\nreason: superseded\ndetail: b.md\nrun: run-0\nat: 2026-12-06T03:00:00Z\nsha256: abc\n-->\n"
)

func unlinkSeed() map[string]string {
	seed := dreamSeed()
	seed[layout.Note(dreamApp, "x.md")] = "---\nname: x\ndescription: about x\ntype: project\n---\nsee [[gone]] and [[retired]]\n"
	seed[layout.ArchivedNote(dreamApp, "gone.md")] = unlinkHeaderLifted + dreamEntry("gone")
	seed[layout.ArchivedNote(dreamApp, "retired.md")] = unlinkHeaderSuperseded + dreamEntry("retired")
	return seed
}

func TestRunnerDreamUnlinkArchived(t *testing.T) {
	t.Run("links to archived notes are rewritten in one commit and one change", func(t *testing.T) {
		f := newDreamFixture(t, unlinkSeed())

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Contains(t, f.read(t, layout.Note(dreamApp, "x.md")), "see gone and [[b]]")
		require.Len(t, f.created, 1)
		assert.Equal(t, changes.KindRewritten, f.created[0].Kind)
		assert.Equal(t, []string{layout.Note(dreamApp, "x.md")}, f.created[0].Paths)
		subjects := gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%s", f.seedHead+"..HEAD")
		assert.Equal(t, "dream: unlink archived notes\n", subjects)
		assert.Equal(t, 1, f.counts(t)["commits"])
	})

	t.Run("a second run changes nothing", func(t *testing.T) {
		f := newDreamFixture(t, unlinkSeed())
		f.run(t)
		head := gittest.RunGit(t, f.cfg.WorkDir, nil, "rev-parse", "HEAD")

		f.run(t)

		assert.Len(t, f.created, 1)
		assert.Equal(t, head, gittest.RunGit(t, f.cfg.WorkDir, nil, "rev-parse", "HEAD"))
	})

	t.Run("a store without such links changes nothing", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())

		f.run(t)

		assert.Empty(t, f.created)
		assert.Empty(t, gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%s", f.seedHead+"..HEAD"))
		assert.NotContains(t, f.counts(t), "commits")
	})
}
