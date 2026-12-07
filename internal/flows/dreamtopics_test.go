package flows

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/runs"
)

const (
	topicGo      = "===TOPIC: go===\nthe go language\n===END===\n"
	topicLinkX   = "===LINK: x.md => go===\n"
	topicSeedGo  = "---\nname: go\ndescription: the go language\nmetadata:\n  type: topic\n---\n\n## Entries\n\n- projects/HOME-dev-app/memory/x.md\n"
	topicSeedOps = "---\nname: ops\ndescription: operations\nmetadata:\n  type: topic\n---\n\n## Entries\n\n- projects/HOME-dev-app/memory/a.md\n"
)

func topicsSeed() map[string]string {
	seed := dreamSeed()
	seed["topics/go.md"] = topicSeedGo
	return seed
}

func TestRunnerDreamTopics(t *testing.T) {
	t.Run("project in scope is sorted and committed", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.topicPlans[dreamApp] = topicGo + topicLinkX

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:HOME-dev-app").Status)
		assert.Contains(t, f.read(t, "topics/go.md"), "- projects/HOME-dev-app/memory/x.md")
		require.Len(t, f.created, 1)
		assert.Equal(t, changes.KindTopics, f.created[0].Kind)
		assert.Equal(t, "sorted by topic", f.created[0].Reason)
		assert.Equal(t, []string{"topics/go.md"}, f.created[0].Paths)
		assert.Contains(t, gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%s", f.seedHead+"..HEAD"), "dream: topics for HOME-dev-app")
		assert.Equal(t, 1, f.counts(t)["topics_created"])
		assert.Equal(t, 1, f.counts(t)["topics_linked"])
		assert.Zero(t, f.counts(t)["topics_rejected"])
	})

	t.Run("never sorted project outside the scope is visited and a sorted one is not", func(t *testing.T) {
		f := newDreamFixture(t, topicsSeed())
		f.markerAtSeed(t)

		f.run(t)

		assert.Equal(t, []string{dreamLib}, f.topicKeys)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:HOME-dev-lib").Status)
		assert.Empty(t, f.rec.stepNamed("topics:"+dreamApp).Step)
	})

	t.Run("nothing answer commits and records nothing", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:HOME-dev-app").Status)
		assert.Empty(t, f.created)
		assert.Empty(t, gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%s", f.seedHead+"..HEAD"))
		assert.False(t, f.exists("topics"))
	})

	t.Run("malformed plan fails the step and the next project still runs", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.topicPlans[dreamApp] = "===TOPIC: go\n"
		f.topicPlans[dreamLib] = topicGo + "===LINK: l.md => go===\n"

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("topics:HOME-dev-app").Status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:HOME-dev-lib").Status)
		assert.Contains(t, f.read(t, "topics/go.md"), "projects/HOME-dev-lib/memory/l.md")
		assert.Empty(t, f.marker(t))
	})

	t.Run("curate runs after a stage one commit and applies a merge", func(t *testing.T) {
		seed := dreamSeed()
		seed["topics/ops.md"] = topicSeedOps
		f := newDreamFixture(t, seed)
		f.topicPlans[dreamApp] = topicGo + topicLinkX
		f.curatePlan = "===TOPIC-MERGE: go <= ops===\n"

		f.run(t)

		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:curate").Status)
		assert.False(t, f.exists("topics/ops.md"))
		assert.Contains(t, f.read(t, "topics/go.md"), "projects/HOME-dev-app/memory/a.md")
		require.Len(t, f.created, 2)
		assert.Equal(t, "topics curated", f.created[1].Reason)
		assert.Equal(t, changes.KindTopics, f.created[1].Kind)
		assert.Contains(t, gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%s", f.seedHead+"..HEAD"), "dream: curate topics")
		assert.Equal(t, 1, f.counts(t)["topics_merged"])
	})

	t.Run("curate does not run when nothing changed since the marker", func(t *testing.T) {
		f := newDreamFixture(t, topicsSeed())
		f.markerAtSeed(t)

		f.run(t)

		assert.Empty(t, f.curateInputs)
		assert.Empty(t, f.rec.stepNamed("topics:curate").Step)
	})

	t.Run("curate runs when a topic file changed since the marker", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.markerAtSeed(t)
		f.pushToCanonical(t, map[string]string{"topics/go.md": topicSeedGo})

		f.run(t)

		require.Len(t, f.curateInputs, 1)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:curate").Status)
	})

	t.Run("curate does not run on a first run without topic commits", func(t *testing.T) {
		f := newDreamFixture(t, topicsSeed())

		f.run(t)

		assert.Empty(t, f.curateInputs)
	})

	t.Run("failed change record reverts the topics commit", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.topicPlans[dreamApp] = topicGo + topicLinkX
		f.createErr = domain.Error(domain.ErrUpstream, "pipeline down")

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("topics:HOME-dev-app").Status)
		assert.False(t, f.exists("topics/go.md"))
		assert.Contains(t, gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%s", f.seedHead+"..HEAD"), "Revert")
	})

	t.Run("model input of both prompts follows the contract", func(t *testing.T) {
		seed := dreamSeed()
		seed["topics/ops.md"] = topicSeedOps
		f := newDreamFixture(t, seed)
		f.topicPlans[dreamApp] = topicGo + topicLinkX

		f.run(t)

		require.Len(t, f.topicInputs, 2)
		assert.Equal(t, "PROMPT:dream-topics\n\nPROJECT: HOME-dev-app\nTOPICS:\nops (1) parent=- : operations\nENTRIES:\n"+
			"--- a.md ---\nname: a\ntype: project\ntopics: ops\ndescription: about a\n"+
			"--- b.md ---\nname: b\ntype: project\ntopics: -\ndescription: about b\n"+
			"--- old.md ---\nname: old\ntype: project\ntopics: -\ndescription: about old\n"+
			"--- x.md ---\nname: x\ntype: project\ntopics: -\ndescription: about x\n", f.topicInputs[0])
		require.Len(t, f.curateInputs, 1)
		assert.Equal(t, "PROMPT:dream-topics-curate\n\nTOPICS:\n"+
			"--- go ---\ndescription: the go language\nparent: -\nentries:\nprojects/HOME-dev-app/memory/x.md | x | about x\n"+
			"--- ops ---\ndescription: operations\nparent: -\nentries:\nprojects/HOME-dev-app/memory/a.md | a | about a\n", f.curateInputs[0])
	})
}
