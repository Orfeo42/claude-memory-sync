package flows

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/dream"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/topics"
)

const (
	dreamFactsOK = "OK"
)

var (
	noteA   = layout.Note("HOME-dev-app", "a.md")
	noteB   = layout.Note("HOME-dev-app", "b.md")
	noteX   = layout.Note("HOME-dev-app", "x.md")
	noteOld = layout.Note("HOME-dev-app", "old.md")
	noteL   = layout.Note("HOME-dev-lib", "l.md")
)

var dreamFactsTopicLine = regexp.MustCompile(`TOPIC: (\S+)`)

func (f *dreamFixture) factsRun(prompt string) (string, bool) {
	switch {
	case strings.HasPrefix(prompt, "PROMPT:dream-facts-judge"):
		f.factsJudged = append(f.factsJudged, prompt)
		return f.factsVerdict, true
	case strings.HasPrefix(prompt, "PROMPT:dream-facts-lift"):
		slug := dreamFactsTopicLine.FindStringSubmatch(prompt)[1]
		f.liftInputs = append(f.liftInputs, prompt)
		return cmp.Or(f.liftPlans[slug], "NOTHING"), true
	case strings.HasPrefix(prompt, "PROMPT:dream-facts"):
		slug := dreamFactsTopicLine.FindStringSubmatch(prompt)[1]
		f.factTopics = append(f.factTopics, slug)
		f.factInputs = append(f.factInputs, prompt)
		plans := f.factPlans[slug]
		if len(plans) == 0 {
			return "NOTHING", true
		}
		f.factPlans[slug] = plans[1:]
		return plans[0], true
	}
	return "", false
}

func (f *dreamFixture) factsMarker(t *testing.T) string {
	t.Helper()
	sha, err := dream.FactsMarker(t.Context(), f.cfg.ReposDir)
	require.NoError(t, err)
	return sha
}

func (f *dreamFixture) factsMarkerAtSeed(t *testing.T) {
	t.Helper()
	require.NoError(t, dream.AdvanceFactsMarker(t.Context(), f.cfg.ReposDir, f.seedHead))
}

func (f *dreamFixture) factRecords() []client.CreateChangeRequest {
	var out []client.CreateChangeRequest
	for _, req := range f.created {
		if req.Kind == changes.KindFacts {
			out = append(out, req)
		}
	}
	return out
}

func (f *dreamFixture) factCounts(t *testing.T) map[string]int {
	t.Helper()
	out := map[string]int{}
	for key, value := range f.counts(t) {
		if strings.HasPrefix(key, "facts_") {
			out[key] = value
		}
	}
	return out
}

func (f *dreamFixture) log(t *testing.T) string {
	t.Helper()
	return gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%s", f.seedHead+"..HEAD")
}

func (r *recorded) stepIndex(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, s := range r.steps {
		if s.Step == name {
			return i
		}
	}
	return -1
}

func factLine(text string, sources ...string) string {
	links := make([]string, 0, len(sources))
	for _, source := range sources {
		links = append(links, "[["+source+"]]")
	}
	return "- " + text + " (sources: " + strings.Join(links, ", ") + ")\n"
}

func topicSeedFacts(slug, parent string, entries []string, facts string) string {
	var out strings.Builder
	out.WriteString(topicSeedEmpty(slug, parent))
	for _, entry := range entries {
		out.WriteString("- " + entry + "\n")
	}
	if facts != "" {
		out.WriteString("\n## Facts\n\n" + facts)
	}
	return out.String()
}

func factsSeed(t *testing.T, pages map[string]string) map[string]string {
	t.Helper()
	seed := dreamSeed()
	maps.Copy(seed, pages)
	return convertedSeed(t, seed)
}

func hierarchySeed(t *testing.T) map[string]string {
	t.Helper()
	return factsSeed(t, map[string]string{
		layout.Topic("software"): topicSeedFacts("software", "", nil, ""),
		layout.Topic("go"):       topicSeedFacts("go", "software", []string{noteX, noteA}, ""),
		layout.Topic("gotest"):   topicSeedFacts("gotest", "go", []string{noteB}, ""),
		layout.Topic("ops"):      topicSeedFacts("ops", "software", []string{noteL}, ""),
	})
}

func liftSeed(t *testing.T) map[string]string {
	t.Helper()
	return factsSeed(t, map[string]string{
		layout.Topic("software"): topicSeedFacts("software", "", nil, ""),
		layout.Topic("go"):       topicSeedFacts("go", "software", []string{noteX, noteA}, factLine("Pin versions.", noteX)),
		layout.Topic("ops"):      topicSeedFacts("ops", "software", []string{noteL}, factLine("Pin versions in lockfiles.", noteL)),
	})
}

func factAdd(slug, text string, sources ...string) string {
	return "===FACT: " + slug + "===\n" + text + "\nsources: " + strings.Join(sources, ", ") + "\n===END===\n"
}

func TestRunnerDreamFacts(t *testing.T) {
	t.Run("first run without marker visits every topic with members deepest first", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, []string{"gotest", "go", "ops"}, f.factTopics)
		for _, slug := range f.factTopics {
			assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("facts:"+slug).Status)
		}
		assert.Empty(t, f.rec.stepNamed("facts:software").Step)
		assert.Empty(t, f.factRecords())
	})

	t.Run("a fact lands on the page with its source in one commit and one record", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))
		f.factPlans["go"] = []string{factAdd("go", "A client needs a grant.", noteX) + factAdd("go", "Pin the toolchain.", noteA)}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Contains(t, f.read(t, layout.Topic("go")), "- A client needs a grant. (sources: [["+noteX+"]])\n")
		assert.Contains(t, f.read(t, layout.Topic("go")), "- Pin the toolchain. (sources: [["+noteA+"]])\n")
		records := f.factRecords()
		require.Len(t, records, 1)
		assert.Equal(t, "facts from 2 notes", records[0].Reason)
		assert.Equal(t, "facts: 2 added, 0 sourced, 0 replaced, 0 dropped, 0 lifted", records[0].Summary)
		assert.Contains(t, records[0].Paths, layout.Topic("go"))
		assert.Equal(t, 1, strings.Count(f.log(t), "dream: facts go"))
		assert.Len(t, f.factsJudged, 1)
	})

	t.Run("second run with nothing changed asks nothing", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))
		f.factPlans["go"] = []string{factAdd("go", "A client needs a grant.", noteX)}
		f.run(t)
		f.factTopics, f.factInputs, f.factsJudged = nil, nil, nil

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Empty(t, f.factTopics)
		assert.Empty(t, f.factsJudged)
	})

	t.Run("a changed note makes only its topics due and only that note is read", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))
		f.run(t)
		f.factTopics, f.factInputs = nil, nil
		f.pushToCanonical(t, map[string]string{noteX: "---\nname: x\ndescription: about x\ntype: project\n---\nx changed body\n"})

		f.run(t)

		assert.Equal(t, []string{"go"}, f.factTopics)
		require.Len(t, f.factInputs, 1)
		assert.Contains(t, f.factInputs[0], "--- "+noteX+" ---\n")
		assert.Contains(t, f.factInputs[0], "x changed body")
		assert.NotContains(t, f.factInputs[0], "--- "+noteA+" ---")
	})

	t.Run("input lists the numbered facts of the topic and its ancestors", func(t *testing.T) {
		f := newDreamFixture(t, factsSeed(t, map[string]string{
			layout.Topic("software"): topicSeedFacts("software", "", nil, factLine("S fact.", noteA)),
			layout.Topic("go"):       topicSeedFacts("go", "software", []string{noteX, noteA}, factLine("G fact.", noteX)),
		}))

		f.run(t)

		require.Len(t, f.factInputs, 1)
		assert.Equal(t, "PROMPT:dream-facts\n\nTOPIC: go\nDESCRIPTION: go\nANCESTORS:\nsoftware: software\nFACTS ALREADY STATED:\ngo#1: G fact.\nsoftware#1: S fact.\nALREADY TAKEN FROM THESE NOTES:\n-\nNOTES:\n"+
			"--- "+noteA+" ---\n---\nname: a\ndescription: about a\ntype: project\n---\na body\n"+
			"--- "+noteX+" ---\n---\nname: x\ndescription: about x\ntype: project\n---\nx body\n", f.factInputs[0])
	})

	t.Run("a topic without facts and ancestors shows dashes", func(t *testing.T) {
		f := newDreamFixture(t, factsSeed(t, map[string]string{
			layout.Topic("go"): topicSeedFacts("go", "", []string{noteX}, ""),
		}))

		f.run(t)

		require.Len(t, f.factInputs, 1)
		assert.Contains(t, f.factInputs[0], "ANCESTORS:\n-\nFACTS ALREADY STATED:\n-\nALREADY TAKEN FROM THESE NOTES:\n-\nNOTES:\n")
	})

	t.Run("input lists facts of unrelated topics that cite a note of the call", func(t *testing.T) {
		f := newDreamFixture(t, factsSeed(t, map[string]string{
			layout.Topic("software"): topicSeedFacts("software", "", nil, factLine("S fact.", noteX)),
			layout.Topic("go"):       topicSeedFacts("go", "software", []string{noteX}, factLine("G fact.", noteX)),
			layout.Topic("ops"):      topicSeedFacts("ops", "", []string{noteL, noteX}, factLine("Ops other.", noteL)+factLine("Ops shared.", noteL, noteX)),
			layout.Topic("sre"):      topicSeedFacts("sre", "", []string{noteA}, factLine("Sre fact.", noteA)),
		}))

		f.run(t)

		var goInput string
		for _, input := range f.factInputs {
			if strings.Contains(input, "TOPIC: go\n") {
				goInput = input
			}
		}
		require.NotEmpty(t, goInput)
		assert.Contains(t, goInput, "ALREADY TAKEN FROM THESE NOTES:\nops#2: Ops shared.\nNOTES:\n")
		assert.NotContains(t, goInput, "Ops other.")
		assert.NotContains(t, goInput, "Sre fact.")
	})

	t.Run("a later topic sees the fact an earlier one wrote from the shared note", func(t *testing.T) {
		f := newDreamFixture(t, factsSeed(t, map[string]string{
			layout.Topic("go"):  topicSeedFacts("go", "", []string{noteX}, ""),
			layout.Topic("ops"): topicSeedFacts("ops", "", []string{noteX}, ""),
		}))
		f.factPlans["go"] = []string{factAdd("go", "Shared statement.", noteX)}

		f.run(t)

		require.Equal(t, []string{"go", "ops"}, f.factTopics)
		assert.Contains(t, f.factInputs[0], "ALREADY TAKEN FROM THESE NOTES:\n-\nNOTES:\n")
		assert.Contains(t, f.factInputs[1], "ALREADY TAKEN FROM THESE NOTES:\ngo#1: Shared statement.\nNOTES:\n")
	})

	t.Run("more than twenty notes are sent in chunks that see the earlier result", func(t *testing.T) {
		seed := dreamSeed()
		var entries []string
		for i := 1; i <= 25; i++ {
			name := fmt.Sprintf("n%02d", i)
			seed[layout.Note("HOME-dev-app", name+".md")] = dreamEntry(name)
			entries = append(entries, layout.Note("HOME-dev-app", name+".md"))
		}
		seed[layout.Topic("big")] = topicSeedFacts("big", "", entries, "")
		f := newDreamFixture(t, convertedSeed(t, seed))
		f.factPlans["big"] = []string{
			factAdd("big", "Big fact.", entries[0]),
			"===FACT-SOURCE: big#1 <= " + entries[20] + "===\n",
		}

		f.run(t)

		require.Len(t, f.factInputs, 2)
		assert.Equal(t, 20, strings.Count(f.factInputs[0], "\n--- "+layout.ProjectsDir()+"/"))
		assert.Equal(t, 5, strings.Count(f.factInputs[1], "\n--- "+layout.ProjectsDir()+"/"))
		assert.NotContains(t, f.factInputs[0], "big#1")
		assert.Contains(t, f.factInputs[1], "big#1: Big fact.\n")
		assert.Contains(t, f.read(t, layout.Topic("big")), "- Big fact. (sources: [["+entries[0]+"]], [["+entries[20]+"]])\n")
		records := f.factRecords()
		require.Len(t, records, 1)
		assert.Equal(t, "facts from 25 notes", records[0].Reason)
		assert.Equal(t, 1, strings.Count(f.log(t), "dream: facts big"))
		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
	})

	t.Run("a lift op is rejected in this stage and the rest is kept", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))
		f.factPlans["go"] = []string{"===FACT-LIFT: software <= go#1, ops#1===\nGeneral.\n===END===\n" + factAdd("go", "Kept fact.", noteX)}

		f.run(t)

		assert.Contains(t, f.read(t, layout.Topic("go")), "- Kept fact.")
		assert.NotContains(t, f.read(t, layout.Topic("software")), "General.")
		assert.Equal(t, 1, f.factCounts(t)["facts_rejected"])
		require.Len(t, f.factsJudged, 1)
		assert.NotContains(t, f.factsJudged[0], "kind: lift")
		assert.Contains(t, f.factsJudged[0], "OP 1\nkind: add\n")
	})

	t.Run("a new fact on an ancestor is filtered before the judge and counted rejected", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))
		f.factPlans["gotest"] = []string{factAdd("go", "Holds for all go.", noteB)}

		f.run(t)

		assert.NotContains(t, f.read(t, layout.Topic("go")), "Holds for all go.")
		assert.Equal(t, 1, f.factCounts(t)["facts_rejected"])
		assert.Empty(t, f.factsJudged)
		assert.Empty(t, f.factRecords())
	})

	t.Run("a source op on an ancestor fact still applies", func(t *testing.T) {
		f := newDreamFixture(t, factsSeed(t, map[string]string{
			layout.Topic("go"):     topicSeedFacts("go", "", []string{noteX}, factLine("Go fact.", noteX)),
			layout.Topic("gotest"): topicSeedFacts("gotest", "go", []string{noteB}, ""),
		}))
		f.factPlans["gotest"] = []string{"===FACT-SOURCE: go#1 <= " + noteB + "===\n"}

		f.run(t)

		assert.Contains(t, f.read(t, layout.Topic("go")), "- Go fact. (sources: [["+noteB+"]], [["+noteX+"]])\n")
		assert.Zero(t, f.factCounts(t)["facts_rejected"])
	})

	t.Run("a fact on an unrelated topic is rejected", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))
		f.factPlans["gotest"] = []string{factAdd("ops", "Wrong place.", noteB)}

		f.run(t)

		assert.NotContains(t, f.read(t, layout.Topic("ops")), "Wrong place.")
		assert.Equal(t, 1, f.factCounts(t)["facts_rejected"])
		assert.Empty(t, f.factRecords())
	})

	t.Run("a source outside the notes of the call is rejected", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))
		f.factPlans["gotest"] = []string{factAdd("gotest", "Cites a stranger.", noteL)}

		f.run(t)

		assert.NotContains(t, f.read(t, layout.Topic("gotest")), "Cites a stranger.")
		assert.Equal(t, 1, f.factCounts(t)["facts_rejected"])
	})

	t.Run("a malformed plan fails that step only and the run is partial", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))
		f.factPlans["go"] = []string{"===FACT: go\n"}
		f.factPlans["ops"] = []string{factAdd("ops", "Ops fact.", noteL)}

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("facts:go").Status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("facts:ops").Status)
		assert.Contains(t, f.read(t, layout.Topic("ops")), "- Ops fact.")
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:rebuild").Status)
	})

	t.Run("a failed change record reverts the facts commit", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))
		f.factPlans["go"] = []string{factAdd("go", "A client needs a grant.", noteX)}
		f.createErr = domain.Error(domain.ErrUpstream, "pipeline down")

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("facts:go").Status)
		assert.NotContains(t, f.read(t, layout.Topic("go")), "A client needs a grant.")
		assert.Contains(t, f.log(t), "Revert")
		assert.Empty(t, f.factsMarker(t))
	})

	t.Run("the summary carries the facts keys", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))
		f.factPlans["go"] = []string{
			"===FACT-LIFT: software <= go#1, ops#1===\nGeneral.\n===END===\n" +
				factAdd("go", "Fact one.", noteX) + factAdd("go", "Fact two.", noteA),
		}
		f.factsVerdict = "BLOCK 2: not in the note"

		f.run(t)

		assert.Equal(t, map[string]int{
			"facts_added": 1, "facts_sourced": 0, "facts_replaced": 0, "facts_dropped": 0,
			"facts_lifted": 0, "facts_blocked": 1, "facts_rejected": 1,
		}, f.factCounts(t))
	})

	t.Run("the rebuild runs after the facts steps", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))

		f.run(t)

		rebuild := f.rec.stepIndex("topics:rebuild")
		require.GreaterOrEqual(t, rebuild, 0)
		for _, slug := range []string{"gotest", "go", "ops"} {
			assert.Less(t, f.rec.stepIndex("facts:"+slug), rebuild)
		}
		assert.Less(t, f.rec.stepIndex("topics:curate"), f.rec.stepIndex("facts:gotest"))
	})
}

func TestRunnerDreamFactsJudge(t *testing.T) {
	t.Run("OK keeps every op and the judge is asked once per plan", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))
		f.factPlans["go"] = []string{factAdd("go", "Fact A.", noteX) + factAdd("go", "Fact B.", noteA)}

		f.run(t)

		assert.Contains(t, f.read(t, layout.Topic("go")), "- Fact A.")
		assert.Contains(t, f.read(t, layout.Topic("go")), "- Fact B.")
		require.Len(t, f.factsJudged, 1)
		assert.Contains(t, f.factsJudged[0], "OP 1\nkind: add\ntarget: go\ntext: Fact A.\nsources:\n--- "+noteX+" ---\n---\nname: x\n")
		assert.Contains(t, f.factsJudged[0], "OP 2\nkind: add\ntarget: go\ntext: Fact B.\nsources:\n--- "+noteA+" ---\n")
		assert.Zero(t, f.factCounts(t)["facts_blocked"])
	})

	t.Run("BLOCK removes only that op", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))
		f.factPlans["go"] = []string{factAdd("go", "Fact A.", noteX) + factAdd("go", "Fact B.", noteA)}
		f.factsVerdict = "BLOCK 2: not in the note\n"

		f.run(t)

		assert.Contains(t, f.read(t, layout.Topic("go")), "- Fact A.")
		assert.NotContains(t, f.read(t, layout.Topic("go")), "Fact B.")
		assert.Equal(t, 1, f.factCounts(t)["facts_blocked"])
		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
	})

	t.Run("a garbage answer fails the step and writes nothing", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))
		f.factPlans["go"] = []string{factAdd("go", "Fact A.", noteX)}
		f.factsVerdict = "looks fine to me"

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("facts:go").Status)
		assert.NotContains(t, f.read(t, layout.Topic("go")), "Fact A.")
		assert.Empty(t, f.factRecords())
	})

	t.Run("a plan with only source and drop ops is not judged", func(t *testing.T) {
		f := newDreamFixture(t, factsSeed(t, map[string]string{
			layout.Topic("go"): topicSeedFacts("go", "", []string{noteX, noteA}, factLine("Old one.", noteA)+factLine("Gone.", noteA)),
		}))
		f.markerAndFactsAtSeed(t)
		f.pushToCanonical(t, map[string]string{noteX: dreamEntry("x") + "more\n"})
		f.factPlans["go"] = []string{"===FACT-SOURCE: go#1 <= " + noteX + "===\n===FACT-DROP: go#2===\n"}

		f.run(t)

		assert.Empty(t, f.factsJudged)
		assert.Contains(t, f.read(t, layout.Topic("go")), "- Old one. (sources: [["+noteA+"]], [["+noteX+"]])\n")
		assert.NotContains(t, f.read(t, layout.Topic("go")), "Gone.")
		records := f.factRecords()
		require.Len(t, records, 1)
		assert.Equal(t, "facts: 0 added, 1 sourced, 0 replaced, 1 dropped, 0 lifted", records[0].Summary)
	})

	t.Run("a replace shows the old text to the judge", func(t *testing.T) {
		f := newDreamFixture(t, factsSeed(t, map[string]string{
			layout.Topic("go"): topicSeedFacts("go", "", []string{noteX, noteA}, factLine("Old text.", noteA)),
		}))
		f.factPlans["go"] = []string{"===FACT-REPLACE: go#1===\nNew text.\nsources: " + noteX + "\n===END===\n"}

		f.run(t)

		require.Len(t, f.factsJudged, 1)
		assert.Contains(t, f.factsJudged[0], "OP 1\nkind: replace\ntarget: go#1\ntext: New text.\nold text: Old text.\nsources:\n--- "+noteX+" ---\n")
		assert.Contains(t, f.read(t, layout.Topic("go")), "- New text. (sources: [["+noteA+"]], [["+noteX+"]])\n")
		assert.Equal(t, 1, f.factCounts(t)["facts_replaced"])
	})
}

func (f *dreamFixture) markerAndFactsAtSeed(t *testing.T) {
	t.Helper()
	f.markerAtSeed(t)
	f.factsMarkerAtSeed(t)
}

func TestDreamFactsBlocked(t *testing.T) {
	judged := map[int]bool{1: true, 3: true}

	t.Run("OK blocks nothing", func(t *testing.T) {
		blocked, err := dreamJudgeBlocked(" OK \n", judged)
		require.NoError(t, err)
		assert.Empty(t, blocked)
	})

	t.Run("lines block the named ops", func(t *testing.T) {
		blocked, err := dreamJudgeBlocked("BLOCK 1: unsupported\n\nBLOCK 3: goes beyond\n", judged)
		require.NoError(t, err)
		assert.Equal(t, map[int]string{1: "BLOCK 1: unsupported", 3: "BLOCK 3: goes beyond"}, blocked)
	})

	t.Run("an op that was not judged is an error", func(t *testing.T) {
		_, err := dreamJudgeBlocked("BLOCK 2: nope", judged)
		require.ErrorIs(t, err, errDreamJudgeLines)
	})

	t.Run("free text is an error", func(t *testing.T) {
		_, err := dreamJudgeBlocked("OK, but check op 1", judged)
		require.ErrorIs(t, err, errDreamJudgeLines)
	})

	t.Run("an empty answer is an error", func(t *testing.T) {
		_, err := dreamJudgeBlocked("  ", judged)
		require.ErrorIs(t, err, errDreamJudgeLines)
	})

	t.Run("OK mixed with a block line is an error", func(t *testing.T) {
		_, err := dreamJudgeBlocked("OK\nBLOCK 1: x", judged)
		require.ErrorIs(t, err, errDreamJudgeLines)
	})
}

func TestDreamFactsAncestors(t *testing.T) {
	known := map[string]topics.Topic{
		"a": {Slug: "a", Parent: "b"},
		"b": {Slug: "b", Parent: "c"},
		"c": {Slug: "c"},
		"d": {Slug: "d", Parent: "e"},
		"e": {Slug: "e", Parent: "d"},
		"f": {Slug: "f", Parent: "ghost"},
	}

	t.Run("nearest parent first up to the root", func(t *testing.T) {
		assert.Equal(t, []string{"b", "c"}, dreamFactsAncestors(known, "a"))
	})

	t.Run("a root has none", func(t *testing.T) {
		assert.Empty(t, dreamFactsAncestors(known, "c"))
	})

	t.Run("a cycle stops", func(t *testing.T) {
		assert.Equal(t, []string{"e"}, dreamFactsAncestors(known, "d"))
	})

	t.Run("a missing parent stops", func(t *testing.T) {
		assert.Empty(t, dreamFactsAncestors(known, "f"))
	})
}

func TestDreamFactsDeepestFirst(t *testing.T) {
	t.Run("deeper topics first then by slug", func(t *testing.T) {
		known := map[string]topics.Topic{
			"root": {Slug: "root"},
			"b":    {Slug: "b", Parent: "root"},
			"a":    {Slug: "a", Parent: "root"},
			"deep": {Slug: "deep", Parent: "a"},
		}

		assert.Equal(t, []string{"deep", "a", "b", "root"}, dreamFactsDeepestFirst(known, []string{"root", "b", "a", "deep"}))
	})
}

func TestRunnerDreamFactsLift(t *testing.T) {
	const liftPlan = "===FACT-LIFT: software <= go#1, ops#1===\nPin dependency versions.\n===END===\n"

	t.Run("two children with facts and no marker lift a fact with the union of sources", func(t *testing.T) {
		f := newDreamFixture(t, liftSeed(t))
		f.liftPlans["software"] = liftPlan

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("facts:lift:software").Status)
		assert.Contains(t, f.read(t, layout.Topic("software")), "- Pin dependency versions. (sources: [["+noteX+"]], [["+noteL+"]])\n")
		assert.NotContains(t, f.read(t, layout.Topic("go")), "Pin versions.")
		assert.NotContains(t, f.read(t, layout.Topic("ops")), "Pin versions in lockfiles.")
		records := f.factRecords()
		require.Len(t, records, 1)
		assert.Equal(t, "generalised from sub-topics", records[0].Reason)
		assert.Equal(t, "facts: 0 added, 0 sourced, 0 replaced, 0 dropped, 1 lifted", records[0].Summary)
		assert.Equal(t, 1, strings.Count(f.log(t), "dream: lift facts to software"))
		assert.Equal(t, 1, f.factCounts(t)["facts_lifted"])
	})

	t.Run("input lists the parent and each child with numbered facts", func(t *testing.T) {
		f := newDreamFixture(t, liftSeed(t))
		f.liftPlans["software"] = liftPlan

		f.run(t)

		require.Len(t, f.liftInputs, 1)
		assert.Equal(t, "PROMPT:dream-facts-lift\n\nTOPIC: software\nDESCRIPTION: software\nFACTS:\n-\nSUB-TOPICS:\n"+
			"--- go ---\ndescription: go\nfacts:\ngo#1: Pin versions.\n"+
			"--- ops ---\ndescription: ops\nfacts:\nops#1: Pin versions in lockfiles.\n", f.liftInputs[0])
		require.Len(t, f.factsJudged, 1)
		assert.Contains(t, f.factsJudged[0], "OP 1\nkind: lift\ntarget: software\ntext: Pin dependency versions.\ngeneralises:\ngo#1: Pin versions.\nops#1: Pin versions in lockfiles.\n")
	})

	t.Run("one child with facts does not qualify", func(t *testing.T) {
		f := newDreamFixture(t, factsSeed(t, map[string]string{
			layout.Topic("software"): topicSeedFacts("software", "", nil, ""),
			layout.Topic("go"):       topicSeedFacts("go", "software", []string{noteX}, factLine("Pin versions.", noteX)),
			layout.Topic("ops"):      topicSeedFacts("ops", "software", []string{noteL}, ""),
		}))

		f.run(t)

		assert.Empty(t, f.liftInputs)
		assert.Empty(t, f.rec.stepNamed("facts:lift:software").Step)
	})

	t.Run("with a marker and no changed child nothing is asked", func(t *testing.T) {
		f := newDreamFixture(t, liftSeed(t))
		f.factsMarkerAtSeed(t)

		f.run(t)

		assert.Empty(t, f.factTopics)
		assert.Empty(t, f.liftInputs)
	})

	t.Run("with a marker a child changed by the facts stage qualifies the parent", func(t *testing.T) {
		f := newDreamFixture(t, liftSeed(t))
		f.markerAndFactsAtSeed(t)
		f.pushToCanonical(t, map[string]string{noteX: dreamEntry("x") + "more\n"})
		f.factPlans["go"] = []string{factAdd("go", "Another go fact.", noteX)}

		f.run(t)

		assert.Equal(t, []string{"go"}, f.factTopics)
		require.Len(t, f.liftInputs, 1)
		assert.Contains(t, f.liftInputs[0], "go#2: Another go fact.\n")
	})

	t.Run("a changed child that holds no facts does not qualify the parent", func(t *testing.T) {
		f := newDreamFixture(t, factsSeed(t, map[string]string{
			layout.Topic("software"): topicSeedFacts("software", "", nil, ""),
			layout.Topic("go"):       topicSeedFacts("go", "software", []string{noteX}, ""),
			layout.Topic("ops"):      topicSeedFacts("ops", "software", []string{noteL}, factLine("Ops fact.", noteL)),
			layout.Topic("sre"):      topicSeedFacts("sre", "software", []string{noteA}, factLine("Sre fact.", noteA)),
		}))
		f.markerAndFactsAtSeed(t)
		f.pushToCanonical(t, map[string]string{noteX: dreamEntry("x") + "more\n"})

		f.run(t)

		assert.Equal(t, []string{"go"}, f.factTopics)
		assert.Empty(t, f.liftInputs)
	})

	t.Run("parents are lifted deepest first", func(t *testing.T) {
		f := newDreamFixture(t, factsSeed(t, map[string]string{
			layout.Topic("software"): topicSeedFacts("software", "", nil, ""),
			layout.Topic("go"):       topicSeedFacts("go", "software", []string{noteX}, factLine("Go fact.", noteX)),
			layout.Topic("ops"):      topicSeedFacts("ops", "software", []string{noteL}, factLine("Ops fact.", noteL)),
			layout.Topic("g1"):       topicSeedFacts("g1", "go", []string{noteB}, factLine("G1 fact.", noteB)),
			layout.Topic("g2"):       topicSeedFacts("g2", "go", []string{noteOld}, factLine("G2 fact.", noteOld)),
		}))

		f.run(t)

		require.Len(t, f.liftInputs, 2)
		assert.Contains(t, f.liftInputs[0], "TOPIC: go\n")
		assert.Contains(t, f.liftInputs[1], "TOPIC: software\n")
		assert.Less(t, f.rec.stepIndex("facts:lift:go"), f.rec.stepIndex("facts:lift:software"))
		assert.Less(t, f.rec.stepIndex("facts:lift:software"), f.rec.stepIndex("topics:rebuild"))
	})

	t.Run("other ops and other targets are rejected", func(t *testing.T) {
		f := newDreamFixture(t, liftSeed(t))
		f.liftPlans["software"] = factAdd("software", "Top fact.", noteX) +
			"===FACT-LIFT: ops <= go#1, ops#1===\nWrong target.\n===END===\n" + liftPlan

		f.run(t)

		assert.Contains(t, f.read(t, layout.Topic("software")), "- Pin dependency versions.")
		assert.NotContains(t, f.read(t, layout.Topic("software")), "Top fact.")
		assert.NotContains(t, f.read(t, layout.Topic("ops")), "Wrong target.")
		assert.Equal(t, 2, f.factCounts(t)["facts_rejected"])
	})

	t.Run("a blocked lift leaves the facts below", func(t *testing.T) {
		f := newDreamFixture(t, liftSeed(t))
		f.liftPlans["software"] = liftPlan
		f.factsVerdict = "BLOCK 1: loses a condition"

		f.run(t)

		assert.NotContains(t, f.read(t, layout.Topic("software")), "Pin dependency versions.")
		assert.Contains(t, f.read(t, layout.Topic("go")), "- Pin versions.")
		assert.Equal(t, 1, f.factCounts(t)["facts_blocked"])
		assert.Empty(t, f.factRecords())
	})

	t.Run("a malformed plan fails the lift step only", func(t *testing.T) {
		f := newDreamFixture(t, liftSeed(t))
		f.liftPlans["software"] = "===FACT-LIFT: software\n"

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("facts:lift:software").Status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:rebuild").Status)
	})

	t.Run("a failed change record reverts the lift commit", func(t *testing.T) {
		f := newDreamFixture(t, liftSeed(t))
		f.liftPlans["software"] = liftPlan
		f.createErr = domain.Error(domain.ErrUpstream, "pipeline down")

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("facts:lift:software").Status)
		assert.NotContains(t, f.read(t, layout.Topic("software")), "Pin dependency versions.")
		assert.Contains(t, f.read(t, layout.Topic("go")), "- Pin versions.")
		assert.Contains(t, f.log(t), "Revert")
	})
}

func TestRunnerDreamFactsMarkers(t *testing.T) {
	t.Run("a clean run advances both markers", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))

		f.run(t)

		assert.Equal(t, f.seedHead, f.marker(t))
		assert.Equal(t, f.seedHead, f.factsMarker(t))
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("advance_facts_marker").Status)
	})

	t.Run("a failed facts step holds back only the facts marker", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))
		f.factPlans["go"] = []string{"===FACT: go\n"}

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, f.seedHead, f.marker(t))
		assert.Empty(t, f.factsMarker(t))
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("advance_marker").Status)
		assert.Equal(t, runs.StepSkipped, f.rec.stepNamed("advance_facts_marker").Status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("facts:ops").Status)
	})

	t.Run("a failed project step holds back only the other marker", func(t *testing.T) {
		f := newDreamFixture(t, hierarchySeed(t))
		f.plans[dreamApp] = "===MERGE: a.md\n"

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Empty(t, f.marker(t))
		assert.Equal(t, f.seedHead, f.factsMarker(t))
		assert.Equal(t, runs.StepSkipped, f.rec.stepNamed("advance_marker").Status)
	})

	t.Run("a failed lift step holds back the facts marker", func(t *testing.T) {
		f := newDreamFixture(t, liftSeed(t))
		f.liftPlans["software"] = "===FACT-LIFT: software\n"

		f.run(t)

		assert.Equal(t, f.seedHead, f.marker(t))
		assert.Empty(t, f.factsMarker(t))
	})
}

func TestRunnerDreamFactsOff(t *testing.T) {
	f := newDreamFixture(t, rulesSeed(t, nil))
	f.params[ParamKnowledgePages] = "false"
	f.rules.plans["tooling"] = []string{skillOp(noteA, noteL)}

	f.run(t)

	assert.Empty(t, f.factTopics)
	assert.Empty(t, f.factInputs)
	assert.Empty(t, f.liftInputs)
	assert.Empty(t, f.factsJudged)
	factsStep := f.rec.stepNamed("facts")
	assert.Equal(t, runs.StepSkipped, factsStep.Status)
	require.NotNil(t, factsStep.OutputTail)
	assert.Contains(t, *factsStep.OutputTail, "knowledge pages are off")
	markerStep := f.rec.stepNamed("advance_facts_marker")
	assert.Equal(t, runs.StepSkipped, markerStep.Status)
	require.NotNil(t, markerStep.OutputTail)
	assert.Contains(t, *markerStep.OutputTail, "turned on again")
	assert.Empty(t, f.factsMarker(t))
	assert.Equal(t, f.seedHead, f.marker(t))
	assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("rules:tooling").Status)
	assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:rebuild").Status)
	assert.Equal(t, runs.StatusSucceeded, f.rec.status)
}
