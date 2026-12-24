package flows

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/topics"
	"claude-memory-sync/internal/workrepo"
)

const (
	topicGo    = "===TOPIC: go===\nthe go language\n===END===\n"
	topicLinkX = "===LINK: x.md => go===\n"
)

var (
	topicSeedGo  = "---\nname: go\ndescription: the go language\ntype: topic\n---\n\n## Entries\n\n- " + noteX + "\n"
	topicSeedOps = "---\nname: ops\ndescription: operations\ntype: topic\n---\n\n## Entries\n\n- " + noteA + "\n"
)

func topicSeedEmpty(slug, parent string) string {
	out := "---\nname: " + slug + "\ndescription: " + slug + "\ntype: topic\n---\n\n"
	if parent != "" {
		out += "Parent: [[" + parent + "]]\n\n"
	}
	return out + "## Entries\n\n"
}

func topicSeedMembers(slug, parent string, entries []string) string {
	var out strings.Builder
	out.WriteString(topicSeedEmpty(slug, parent))
	for _, entry := range entries {
		out.WriteString("- " + entry + "\n")
	}
	return out.String()
}

func pagesSeed(t *testing.T, pages map[string]string) map[string]string {
	t.Helper()
	seed := dreamSeed()
	maps.Copy(seed, pages)
	return convertedSeed(t, seed)
}

func convertedSeed(t *testing.T, seed map[string]string) map[string]string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range seed {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
	}
	paths, err := topics.Rebuild(dir)
	require.NoError(t, err)
	for _, rel := range paths {
		content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if errors.Is(err, fs.ErrNotExist) {
			delete(seed, rel)
			continue
		}
		require.NoError(t, err)
		seed[rel] = string(content)
	}
	return seed
}

func topicsSeed(t *testing.T) map[string]string {
	t.Helper()
	seed := dreamSeed()
	seed[layout.Topic("go")] = topicSeedGo
	return convertedSeed(t, seed)
}

func TestRunnerDreamTopics(t *testing.T) {
	t.Run("project in scope is sorted and committed", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.topicPlans[dreamApp] = topicGo + topicLinkX

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:HOME-dev-app").Status)
		assert.Contains(t, f.read(t, layout.Topic("go")), "- [["+noteX+"]]: about x")
		require.Len(t, f.created, 1)
		assert.Equal(t, changes.KindTopics, f.created[0].Kind)
		assert.Equal(t, "sorted by topic", f.created[0].Reason)
		assert.Equal(t, []string{layout.TopicsIndex(), layout.Topic("go")}, f.created[0].Paths)
		assert.Contains(t, gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%s", f.seedHead+"..HEAD"), "dream: topics for HOME-dev-app")
		assert.Equal(t, 1, f.counts(t)["topics_created"])
		assert.Equal(t, 1, f.counts(t)["topics_linked"])
		assert.Zero(t, f.counts(t)["topics_rejected"])
	})

	t.Run("project outside the scope with an unsorted entry is visited", func(t *testing.T) {
		seed := dreamSeed()
		seed[layout.Topic("go")] = topicSeedGo + "- " + noteL + "\n"
		f := newDreamFixture(t, seed)
		f.markerAtSeed(t)

		f.run(t)

		assert.Equal(t, []string{dreamApp}, f.topicKeys)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:"+dreamApp).Status)
		assert.Empty(t, f.rec.stepNamed("topics:"+dreamLib).Step)
	})

	t.Run("project outside the scope with every entry sorted is not visited", func(t *testing.T) {
		seed := dreamSeed()
		seed[layout.Topic("go")] = topicSeedGo + "- " + noteL + "\n"
		seed[layout.Topic("ops")] = topicSeedOps + "- " + noteB + "\n- " + noteOld + "\n"
		f := newDreamFixture(t, seed)
		f.markerAtSeed(t)

		f.run(t)

		assert.Empty(t, f.topicKeys)
		assert.Empty(t, f.rec.stepNamed("topics:"+dreamApp).Step)
		assert.Empty(t, f.rec.stepNamed("topics:"+dreamLib).Step)
	})

	t.Run("nothing answer commits and records nothing", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:HOME-dev-app").Status)
		assert.Empty(t, f.created)
		assert.Empty(t, gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%s", f.seedHead+"..HEAD"))
		assert.False(t, f.exists(layout.TopicsDir()))
	})

	t.Run("malformed plan fails the step and the next project still runs", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.topicPlans[dreamApp] = "===TOPIC: go\n"
		f.topicPlans[dreamLib] = topicGo + "===LINK: l.md => go===\n"

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("topics:HOME-dev-app").Status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:HOME-dev-lib").Status)
		assert.Contains(t, f.read(t, layout.Topic("go")), layout.Note("HOME-dev-lib", "l.md"))
		assert.Empty(t, f.marker(t))
	})

	t.Run("curate runs after a stage one commit and applies a merge", func(t *testing.T) {
		seed := dreamSeed()
		seed[layout.Topic("ops")] = topicSeedOps
		f := newDreamFixture(t, convertedSeed(t, seed))
		f.topicPlans[dreamApp] = topicGo + topicLinkX
		f.curatePlan = "===TOPIC-MERGE: go <= ops===\n"

		f.run(t)

		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:curate").Status)
		assert.False(t, f.exists(layout.Topic("ops")))
		assert.Contains(t, f.read(t, layout.Topic("go")), layout.Note("HOME-dev-app", "a.md"))
		require.Len(t, f.created, 2)
		assert.Equal(t, "topics curated", f.created[1].Reason)
		assert.Equal(t, changes.KindTopics, f.created[1].Kind)
		assert.Contains(t, gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%s", f.seedHead+"..HEAD"), "dream: curate topics")
		assert.Equal(t, 1, f.counts(t)["topics_merged"])
	})

	t.Run("curate does not run when nothing changed since the marker", func(t *testing.T) {
		f := newDreamFixture(t, topicsSeed(t))
		f.markerAtSeed(t)

		f.run(t)

		assert.Empty(t, f.curateInputs)
		assert.Empty(t, f.rec.stepNamed("topics:curate").Step)
	})

	t.Run("curate runs when more than seven topics have no parent", func(t *testing.T) {
		seed := dreamSeed()
		seed[layout.Topic("go")] = topicSeedGo + "- " + noteL + "\n"
		seed[layout.Topic("ops")] = topicSeedOps + "- " + noteB + "\n- " + noteOld + "\n"
		for _, slug := range []string{"t1", "t2", "t3", "t4", "t5", "t6"} {
			seed[layout.Topic(slug)] = topicSeedEmpty(slug, "")
		}
		f := newDreamFixture(t, seed)
		f.markerAtSeed(t)

		f.run(t)

		require.Len(t, f.curateInputs, 1)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:curate").Status)
	})

	t.Run("curate does not run with seven roots and nothing changed", func(t *testing.T) {
		seed := dreamSeed()
		seed[layout.Topic("go")] = topicSeedGo + "- " + noteL + "\n"
		seed[layout.Topic("ops")] = topicSeedOps + "- " + noteB + "\n- " + noteOld + "\n"
		for _, slug := range []string{"t1", "t2", "t3", "t4", "t5"} {
			seed[layout.Topic(slug)] = topicSeedEmpty(slug, "")
		}
		f := newDreamFixture(t, convertedSeed(t, seed))
		f.markerAtSeed(t)

		f.run(t)

		assert.Empty(t, f.curateInputs)
	})

	t.Run("curate input lists a grouping topic without entries", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.markerAtSeed(t)
		f.pushToCanonical(t, map[string]string{
			layout.Topic("go"):    topicSeedEmpty("go", "tools") + "- " + noteX + "\n",
			layout.Topic("tools"): topicSeedEmpty("tools", ""),
		})

		f.run(t)

		require.Len(t, f.curateInputs, 1)
		assert.Contains(t, f.curateInputs[0], "--- tools ---\ndescription: tools\nparent: -\nrelated: -\nentries:\n")
		assert.NotContains(t, f.curateInputs[0], "--- tools ---\ndescription: tools\nparent: -\nrelated: -\nentries:\nprojects")
	})

	t.Run("curate runs when a topic file changed since the marker", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.markerAtSeed(t)
		f.pushToCanonical(t, map[string]string{layout.Topic("go"): topicSeedGo})

		f.run(t)

		require.Len(t, f.curateInputs, 1)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:curate").Status)
	})

	t.Run("curate does not run on a first run without topic commits", func(t *testing.T) {
		f := newDreamFixture(t, topicsSeed(t))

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
		assert.False(t, f.exists(layout.Topic("go")))
		assert.Contains(t, gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%s", f.seedHead+"..HEAD"), "Revert")
	})

	t.Run("model input of both prompts follows the contract", func(t *testing.T) {
		seed := dreamSeed()
		seed[layout.Topic("ops")] = topicSeedOps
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
			"--- go ---\ndescription: the go language\nparent: -\nrelated: -\nentries:\n"+noteX+" | x | about x\n"+
			"--- ops ---\ndescription: operations\nparent: -\nrelated: -\nentries:\n"+noteA+" | a | about a\n", f.curateInputs[0])
	})
}

func sortedTopicsSeed() map[string]string {
	seed := dreamSeed()
	seed[layout.Topic("go")] = topicSeedGo + "- " + noteL + "\n"
	seed[layout.Topic("ops")] = topicSeedOps + "- " + noteB + "\n- " + noteOld + "\n"
	return seed
}

func TestRunnerDreamTopicsCurate(t *testing.T) {
	t.Run("relate is applied to both pages and recorded", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.markerAtSeed(t)
		f.pushToCanonical(t, map[string]string{layout.Topic("go"): topicSeedGo, layout.Topic("ops"): topicSeedOps})
		f.curatePlan = "===RELATE: go <=> ops===\ngo services are deployed and run through ops\n===END===\n"

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:curate").Status)
		assert.Contains(t, f.read(t, layout.Topic("go")), "- [[ops]]: go services are deployed and run through ops")
		assert.Contains(t, f.read(t, layout.Topic("ops")), "- [[go]]: go services are deployed and run through ops")
		index := slices.IndexFunc(f.created, func(req client.CreateChangeRequest) bool { return req.Reason == "topics curated" })
		require.GreaterOrEqual(t, index, 0)
		assert.Equal(t, changes.KindTopics, f.created[index].Kind)
		assert.Contains(t, f.created[index].Summary, "1 topic relation added")
		assert.Contains(t, f.created[index].Paths, layout.Topic("go"))
		assert.Contains(t, f.created[index].Paths, layout.Topic("ops"))
	})

	t.Run("input lists the current relations of each topic", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.markerAtSeed(t)
		f.pushToCanonical(t, map[string]string{
			layout.Topic("go"):  "---\nname: go\ndescription: the go language\ntype: topic\n---\n\n## Related\n\n- [[ops]]: go ships through ops\n\n## Notes\n\n- [[" + noteX + "]]: about x\n",
			layout.Topic("ops"): "---\nname: ops\ndescription: operations\ntype: topic\n---\n\n## Related\n\n- [[go]]: go ships through ops\n\n## Notes\n\n- [[" + noteA + "]]: about a\n",
			layout.Topic("sre"): "---\nname: sre\ndescription: reliability\ntype: topic\n---\n\n## Notes\n\n- [[" + noteB + "]]: about b\n",
		})

		f.run(t)

		require.Len(t, f.curateInputs, 1)
		assert.Contains(t, f.curateInputs[0], "--- go ---\ndescription: the go language\nparent: -\nrelated: ops (go ships through ops)\nentries:\n")
		assert.Contains(t, f.curateInputs[0], "--- ops ---\ndescription: operations\nparent: -\nrelated: go (go ships through ops)\nentries:\n")
		assert.Contains(t, f.curateInputs[0], "--- sre ---\ndescription: reliability\nparent: -\nrelated: -\nentries:\n")
	})

	t.Run("a refresh commit makes curate due once in the same run", func(t *testing.T) {
		f := newDreamFixture(t, sortedTopicsSeed())
		f.markerAtSeed(t)

		f.run(t)
		assert.Len(t, f.curateInputs, 1)
		require.Len(t, f.created, 1)

		f.run(t)
		assert.Len(t, f.curateInputs, 1)
	})
}

func TestRunnerDreamTopicsRebuild(t *testing.T) {
	t.Run("old format topic files become pages in one commit with one record", func(t *testing.T) {
		f := newDreamFixture(t, sortedTopicsSeed())
		f.markerAtSeed(t)

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("refresh_topics").Status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:rebuild").Status)
		assert.Contains(t, f.read(t, layout.Topic("go")), "## Notes\n\n- [["+noteX+"]]: about x")
		assert.NotContains(t, f.read(t, layout.Topic("go")), "## Entries")
		assert.Contains(t, f.read(t, layout.TopicsIndex()), "- go: the go language")
		require.Len(t, f.created, 1)
		assert.Equal(t, changes.KindTopics, f.created[0].Kind)
		assert.Equal(t, "rebuilt topic pages and index", f.created[0].Reason)
		assert.Equal(t, []string{layout.TopicsIndex(), layout.Topic("go"), layout.Topic("ops")}, f.created[0].Paths)
		assert.Equal(t, "dream: rebuild topic pages\n", gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%s", f.seedHead+"..HEAD"))
		assert.Equal(t, 1, f.counts(t)["commits"])
	})

	t.Run("pages already up to date make no commit", func(t *testing.T) {
		f := newDreamFixture(t, convertedSeed(t, sortedTopicsSeed()))
		f.markerAtSeed(t)

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:rebuild").Status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("refresh_topics").Status)
		assert.Empty(t, f.created)
		assert.Empty(t, gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%s", f.seedHead+"..HEAD"))
	})

	t.Run("old facts sections leave in a change of their own and stay gone after the merge is undone", func(t *testing.T) {
		seed := pagesSeed(t, map[string]string{
			layout.Topic("go"):  topicSeedMembers("go", "", []string{noteA, noteB}),
			layout.Topic("ops"): topicSeedMembers("ops", "", []string{noteX, noteOld}),
			layout.Topic("sre"): topicSeedMembers("sre", "", []string{noteL}),
		})
		for _, slug := range []string{"go", "ops", "sre"} {
			seed[layout.Topic(slug)] += "\n## Facts\n\n- an old fact [[" + noteA + "]]\n"
		}
		f := newDreamFixture(t, seed)
		f.plans[dreamApp] = dreamMerge

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("refresh_topics").Status)
		require.GreaterOrEqual(t, len(f.created), 2)
		assert.Equal(t, changes.KindTopics, f.created[0].Kind)
		assert.Equal(t, []string{layout.Topic("go"), layout.Topic("ops"), layout.Topic("sre")}, f.created[0].Paths)
		assert.Equal(t, changes.KindMerged, f.created[1].Kind)
		assert.ElementsMatch(t, []string{noteA, noteB, layout.Topic("go")}, f.created[1].Paths)

		_, err := workrepo.Revert(t.Context(), f.cfg.WorkDir, f.created[1].CommitSHA)

		require.NoError(t, err)
		assert.True(t, f.exists(noteB))
		assert.NotContains(t, f.read(t, layout.Topic("go")), "## Facts")
		assert.NotContains(t, f.read(t, layout.Topic("ops")), "## Facts")
		assert.NotContains(t, f.read(t, layout.Topic("sre")), "## Facts")
	})

	t.Run("failed change record reverts the rebuild commit", func(t *testing.T) {
		f := newDreamFixture(t, sortedTopicsSeed())
		f.markerAtSeed(t)
		f.createErr = domain.Error(domain.ErrUpstream, "pipeline down")

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("refresh_topics").Status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("topics:rebuild").Status)
		assert.Contains(t, f.read(t, layout.Topic("go")), "## Entries")
		assert.False(t, f.exists(layout.TopicsIndex()))
		assert.Contains(t, gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%s", f.seedHead+"..HEAD"), "Revert")
		assert.Equal(t, 4, f.counts(t)["commits"])
	})
}
