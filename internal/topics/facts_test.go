package topics_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/topics"
)

func seedFacts(t *testing.T, dir, slug, parent string, facts []topics.Fact, entries ...string) {
	t.Helper()
	saveTopic(t, dir, topics.Topic{Slug: slug, Description: "Desc " + slug, Parent: parent, Facts: facts, Entries: entries})
}

func factsOf(t *testing.T, dir, slug string) []topics.Fact {
	t.Helper()
	return mustLoad(t, dir)[slug].Facts
}

func TestApplyFactsAdd(t *testing.T) {
	t.Run("appends a fact with sorted sources and renders the page", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", []topics.Fact{{Text: "Old.", Sources: []string{appEntry}}}, appOther)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{
			{Kind: topics.FactAdd, Slug: "keycloak", Text: "New  fact.", Sources: []string{libEntry, appEntry, libEntry}},
		}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, 1, result.Added)
		assert.Empty(t, result.Rejected)
		assert.Equal(t, []string{"topics/keycloak.md"}, result.Paths)
		assert.Equal(t, []topics.Fact{
			{Text: "Old.", Sources: []string{appEntry}},
			{Text: "New fact.", Sources: []string{appEntry, libEntry}},
		}, factsOf(t, dir, "keycloak"))
		assert.Contains(t, readFile(t, dir, "topics/keycloak.md"), "- New fact. (sources: [["+appEntry+"]], [["+libEntry+"]])\n")
	})

	t.Run("same text merges the sources and counts as sourced", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", []topics.Fact{{Text: "A client needs a grant.", Sources: []string{appEntry}}}, appOther)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{
			{Kind: topics.FactAdd, Slug: "keycloak", Text: "a client   needs a GRANT.", Sources: []string{libEntry}},
		}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, 0, result.Added)
		assert.Equal(t, 1, result.Sourced)
		assert.Equal(t, []topics.Fact{{Text: "A client needs a grant.", Sources: []string{appEntry, libEntry}}}, factsOf(t, dir, "keycloak"))
	})

	t.Run("same text with known sources changes nothing", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", []topics.Fact{{Text: "Fact.", Sources: []string{appEntry}}}, appOther)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{{Kind: topics.FactAdd, Slug: "keycloak", Text: "fact.", Sources: []string{appEntry}}}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, 0, result.Added+result.Sourced)
		assert.False(t, result.Changed())
	})

	t.Run("two adds of the same text in one plan merge", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", nil, appOther)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{
			{Kind: topics.FactAdd, Slug: "keycloak", Text: "Fact.", Sources: []string{appEntry}},
			{Kind: topics.FactAdd, Slug: "keycloak", Text: "fact.", Sources: []string{libEntry}},
		}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, 1, result.Added)
		assert.Equal(t, 1, result.Sourced)
		assert.Equal(t, []topics.Fact{{Text: "Fact.", Sources: []string{appEntry, libEntry}}}, factsOf(t, dir, "keycloak"))
	})

	t.Run("invalid sources are skipped while one valid source remains", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", nil, appOther)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{
			{Kind: topics.FactAdd, Slug: "keycloak", Text: "Fact.", Sources: []string{"projects/HOME-dev-app/memory/ghost.md", appEntry}},
		}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, 1, result.Added)
		assert.Equal(t, []topics.Fact{{Text: "Fact.", Sources: []string{appEntry}}}, factsOf(t, dir, "keycloak"))
	})
}

func TestApplyFactsSource(t *testing.T) {
	t.Run("adds only the missing sources", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", []topics.Fact{{Text: "Fact.", Sources: []string{appEntry}}}, appOther)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{
			{Kind: topics.FactSource, Slug: "keycloak", Index: 1, Sources: []string{appEntry, libEntry}},
		}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, 1, result.Sourced)
		assert.Equal(t, []topics.Fact{{Text: "Fact.", Sources: []string{appEntry, libEntry}}}, factsOf(t, dir, "keycloak"))
	})

	t.Run("no new source is not counted", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", []topics.Fact{{Text: "Fact.", Sources: []string{appEntry}}}, appOther)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{
			{Kind: topics.FactSource, Slug: "keycloak", Index: 1, Sources: []string{appEntry}},
		}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, 0, result.Sourced)
		assert.Empty(t, result.Rejected)
		assert.False(t, result.Changed())
	})
}

func TestApplyFactsReplace(t *testing.T) {
	t.Run("new text keeps the old sources and adds the given ones", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", []topics.Fact{{Text: "Old.", Sources: []string{libEntry}}}, appOther)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{
			{Kind: topics.FactReplace, Slug: "keycloak", Index: 1, Text: "Corrected.", Sources: []string{appEntry}},
		}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, 1, result.Replaced)
		assert.Equal(t, []topics.Fact{{Text: "Corrected.", Sources: []string{appEntry, libEntry}}}, factsOf(t, dir, "keycloak"))
		assert.NotContains(t, readFile(t, dir, "topics/keycloak.md"), "Old.")
	})

	t.Run("without sources the old ones stay", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", []topics.Fact{{Text: "Old.", Sources: []string{libEntry}}}, appOther)
		_, err := topics.ApplyFacts(dir, []topics.FactOp{{Kind: topics.FactReplace, Slug: "keycloak", Index: 1, Text: "Corrected."}}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, []topics.Fact{{Text: "Corrected.", Sources: []string{libEntry}}}, factsOf(t, dir, "keycloak"))
	})
}

func TestApplyFactsDrop(t *testing.T) {
	t.Run("removes the fact", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", []topics.Fact{
			{Text: "One.", Sources: []string{appEntry}},
			{Text: "Two.", Sources: []string{appEntry}},
		}, appOther)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{{Kind: topics.FactDrop, Slug: "keycloak", Index: 1}}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, 1, result.Dropped)
		assert.Equal(t, []topics.Fact{{Text: "Two.", Sources: []string{appEntry}}}, factsOf(t, dir, "keycloak"))
	})
}

func TestApplyFactsSnapshot(t *testing.T) {
	t.Run("drop 1 and replace 2 in one plan both hit the original facts", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", []topics.Fact{
			{Text: "One.", Sources: []string{appEntry}},
			{Text: "Two.", Sources: []string{appEntry}},
			{Text: "Three.", Sources: []string{appEntry}},
		}, appOther)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{
			{Kind: topics.FactDrop, Slug: "keycloak", Index: 1},
			{Kind: topics.FactReplace, Slug: "keycloak", Index: 2, Text: "Two fixed."},
		}, topics.FactScope{})
		require.NoError(t, err)
		assert.Empty(t, result.Rejected)
		assert.Equal(t, []topics.Fact{
			{Text: "Two fixed.", Sources: []string{appEntry}},
			{Text: "Three.", Sources: []string{appEntry}},
		}, factsOf(t, dir, "keycloak"))
	})

	t.Run("a new fact is appended after the existing ones", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", []topics.Fact{{Text: "One.", Sources: []string{appEntry}}}, appOther)
		_, err := topics.ApplyFacts(dir, []topics.FactOp{
			{Kind: topics.FactDrop, Slug: "keycloak", Index: 1},
			{Kind: topics.FactAdd, Slug: "keycloak", Text: "Fresh.", Sources: []string{appEntry}},
			{Kind: topics.FactSource, Slug: "keycloak", Index: 2, Sources: []string{appEntry}},
		}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, []topics.Fact{{Text: "Fresh.", Sources: []string{appEntry}}}, factsOf(t, dir, "keycloak"))
	})

	t.Run("a second op on the same fact is rejected", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", []topics.Fact{{Text: "One.", Sources: []string{appEntry}}}, appOther)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{
			{Kind: topics.FactDrop, Slug: "keycloak", Index: 1},
			{Kind: topics.FactReplace, Slug: "keycloak", Index: 1, Text: "Again."},
		}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, 1, result.Dropped)
		assert.Equal(t, []topics.Rejected{{Op: "FACT-REPLACE: keycloak#1", Reason: "fact already changed by this plan"}}, result.Rejected)
	})
}

func TestApplyFactsRejections(t *testing.T) {
	facts := []topics.Fact{{Text: "One.", Sources: []string{appEntry}}}
	reject := func(t *testing.T, op topics.FactOp, scope topics.FactScope) topics.Rejected {
		t.Helper()
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", facts, appOther)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{op}, scope)
		require.NoError(t, err)
		require.Len(t, result.Rejected, 1)
		assert.False(t, result.Changed())
		assert.Equal(t, facts, factsOf(t, dir, "keycloak"))
		return result.Rejected[0]
	}

	t.Run("unknown topic", func(t *testing.T) {
		rejected := reject(t, topics.FactOp{Kind: topics.FactDrop, Slug: "ghost", Index: 1}, topics.FactScope{})
		assert.Equal(t, topics.Rejected{Op: "FACT-DROP: ghost#1", Reason: "unknown topic"}, rejected)
	})

	t.Run("target outside the scope", func(t *testing.T) {
		rejected := reject(t, topics.FactOp{Kind: topics.FactDrop, Slug: "keycloak", Index: 1}, topics.FactScope{Targets: []string{"other"}})
		assert.Equal(t, "topic not allowed", rejected.Reason)
	})

	t.Run("index too high", func(t *testing.T) {
		rejected := reject(t, topics.FactOp{Kind: topics.FactDrop, Slug: "keycloak", Index: 2}, topics.FactScope{})
		assert.Equal(t, "fact index out of range", rejected.Reason)
	})

	t.Run("index zero", func(t *testing.T) {
		rejected := reject(t, topics.FactOp{Kind: topics.FactSource, Slug: "keycloak", Index: 0, Sources: []string{libEntry}}, topics.FactScope{})
		assert.Equal(t, "fact index out of range", rejected.Reason)
	})

	t.Run("source outside the scope", func(t *testing.T) {
		rejected := reject(t, topics.FactOp{Kind: topics.FactAdd, Slug: "keycloak", Text: "New.", Sources: []string{libEntry}}, topics.FactScope{Sources: []string{appEntry}})
		assert.Equal(t, topics.Rejected{Op: "FACT: keycloak", Reason: "no valid source"}, rejected)
	})

	t.Run("source file missing", func(t *testing.T) {
		rejected := reject(t, topics.FactOp{Kind: topics.FactAdd, Slug: "keycloak", Text: "New.", Sources: []string{"projects/HOME-dev-app/memory/ghost.md"}}, topics.FactScope{})
		assert.Equal(t, "no valid source", rejected.Reason)
	})

	t.Run("source path not shaped like a note", func(t *testing.T) {
		rejected := reject(t, topics.FactOp{Kind: topics.FactAdd, Slug: "keycloak", Text: "New.", Sources: []string{"topics/keycloak.md"}}, topics.FactScope{})
		assert.Equal(t, "no valid source", rejected.Reason)
	})

	t.Run("source is a MEMORY.md index", func(t *testing.T) {
		rejected := reject(t, topics.FactOp{Kind: topics.FactAdd, Slug: "keycloak", Text: "New.", Sources: []string{"projects/HOME-dev-app/memory/MEMORY.md"}}, topics.FactScope{})
		assert.Equal(t, "no valid source", rejected.Reason)
	})

	t.Run("add without sources", func(t *testing.T) {
		rejected := reject(t, topics.FactOp{Kind: topics.FactAdd, Slug: "keycloak", Text: "New."}, topics.FactScope{})
		assert.Equal(t, "no valid source", rejected.Reason)
	})

	t.Run("source op without a valid source", func(t *testing.T) {
		rejected := reject(t, topics.FactOp{Kind: topics.FactSource, Slug: "keycloak", Index: 1, Sources: []string{"x.md"}}, topics.FactScope{})
		assert.Equal(t, topics.Rejected{Op: "FACT-SOURCE: keycloak#1 <= x.md", Reason: "no valid source"}, rejected)
	})

	t.Run("replace with only invalid sources", func(t *testing.T) {
		rejected := reject(t, topics.FactOp{Kind: topics.FactReplace, Slug: "keycloak", Index: 1, Text: "New.", Sources: []string{"x.md"}}, topics.FactScope{})
		assert.Equal(t, "no valid source", rejected.Reason)
	})

	t.Run("empty text", func(t *testing.T) {
		rejected := reject(t, topics.FactOp{Kind: topics.FactAdd, Slug: "keycloak", Sources: []string{appEntry}}, topics.FactScope{})
		assert.Equal(t, "invalid fact text", rejected.Reason)
	})

	t.Run("text over 600 characters", func(t *testing.T) {
		rejected := reject(t, topics.FactOp{Kind: topics.FactReplace, Slug: "keycloak", Index: 1, Text: strings.Repeat("a", 601)}, topics.FactScope{})
		assert.Equal(t, "invalid fact text", rejected.Reason)
	})

	t.Run("text with a secret", func(t *testing.T) {
		rejected := reject(t, topics.FactOp{Kind: topics.FactAdd, Slug: "keycloak", Text: "key AKIAIOSFODNN7EXAMPLE leaked", Sources: []string{appEntry}}, topics.FactScope{})
		assert.Equal(t, "invalid fact text", rejected.Reason)
	})

	t.Run("text with a hidden character", func(t *testing.T) {
		rejected := reject(t, topics.FactOp{Kind: topics.FactAdd, Slug: "keycloak", Text: "zero" + string(rune(0x200b)) + "width", Sources: []string{appEntry}}, topics.FactScope{})
		assert.Equal(t, "invalid fact text", rejected.Reason)
	})

	t.Run("text of exactly 600 characters is accepted", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", facts, appOther)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{{Kind: topics.FactAdd, Slug: "keycloak", Text: strings.Repeat("a", 600), Sources: []string{appEntry}}}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, 1, result.Added)
	})

	t.Run("unknown operation", func(t *testing.T) {
		rejected := reject(t, topics.FactOp{Kind: "bogus", Slug: "keycloak"}, topics.FactScope{})
		assert.Equal(t, topics.Rejected{Op: "unknown: bogus", Reason: "unknown operation"}, rejected)
	})
}

func TestApplyFactsScope(t *testing.T) {
	t.Run("targets and sources that match are accepted", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", nil, appOther)
		seedFacts(t, dir, "other", "", nil, libEntry)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{
			{Kind: topics.FactAdd, Slug: "keycloak", Text: "In scope.", Sources: []string{appEntry, libEntry}},
			{Kind: topics.FactAdd, Slug: "other", Text: "Out of scope.", Sources: []string{appEntry}},
		}, topics.FactScope{Targets: []string{"keycloak"}, Sources: []string{appEntry}})
		require.NoError(t, err)
		assert.Equal(t, 1, result.Added)
		require.Len(t, result.Rejected, 1)
		assert.Equal(t, "FACT: other", result.Rejected[0].Op)
		assert.Equal(t, []topics.Fact{{Text: "In scope.", Sources: []string{appEntry}}}, factsOf(t, dir, "keycloak"))
	})
}

func TestApplyFactsLift(t *testing.T) {
	seedTree := func(t *testing.T) string {
		t.Helper()
		dir := workTree(t)
		seedFacts(t, dir, "identity", "", nil)
		seedFacts(t, dir, "keycloak", "identity", []topics.Fact{
			{Text: "Keycloak tokens expire.", Sources: []string{appEntry}},
			{Text: "Keep.", Sources: []string{appEntry}},
		}, appOther)
		seedFacts(t, dir, "ldap", "identity", []topics.Fact{{Text: "LDAP tokens expire.", Sources: []string{libEntry}}}, appOther)
		return dir
	}
	liftOp := topics.FactOp{
		Kind: topics.FactLift, Slug: "identity", Text: "Tokens expire.",
		From: []topics.FactRef{{Slug: "keycloak", Index: 1}, {Slug: "ldap", Index: 1}},
	}

	t.Run("generalises, unions the sources and removes the facts below", func(t *testing.T) {
		dir := seedTree(t)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{liftOp}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, 1, result.Lifted)
		assert.Empty(t, result.Rejected)
		assert.Equal(t, []string{"topics/identity.md", "topics/keycloak.md", "topics/ldap.md"}, result.Paths)
		assert.Equal(t, []topics.Fact{{Text: "Tokens expire.", Sources: []string{appEntry, libEntry}}}, factsOf(t, dir, "identity"))
		assert.Equal(t, []topics.Fact{{Text: "Keep.", Sources: []string{appEntry}}}, factsOf(t, dir, "keycloak"))
		assert.Empty(t, factsOf(t, dir, "ldap"))
		assert.Contains(t, readFile(t, dir, "topics/identity.md"), "- Tokens expire. (sources: [["+appEntry+"]], [["+libEntry+"]])\n")
	})

	t.Run("merges into an existing fact with the same text", func(t *testing.T) {
		dir := seedTree(t)
		seedFacts(t, dir, "identity", "", []topics.Fact{{Text: "tokens  EXPIRE.", Sources: []string{appOther}}})
		_, err := topics.ApplyFacts(dir, []topics.FactOp{liftOp}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, []topics.Fact{{Text: "tokens EXPIRE.", Sources: []string{appEntry, appOther, libEntry}}}, factsOf(t, dir, "identity"))
	})

	t.Run("from facts on a single topic are rejected", func(t *testing.T) {
		dir := seedTree(t)
		op := topics.FactOp{Kind: topics.FactLift, Slug: "identity", Text: "T.", From: []topics.FactRef{{Slug: "keycloak", Index: 1}, {Slug: "keycloak", Index: 2}}}
		result, err := topics.ApplyFacts(dir, []topics.FactOp{op}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, []topics.Rejected{{Op: "FACT-LIFT: identity <= keycloak#1, keycloak#2", Reason: "lift needs facts from at least 2 topics"}}, result.Rejected)
		assert.False(t, result.Changed())
	})

	t.Run("a single reference is rejected", func(t *testing.T) {
		dir := seedTree(t)
		op := topics.FactOp{Kind: topics.FactLift, Slug: "identity", Text: "T.", From: []topics.FactRef{{Slug: "keycloak", Index: 1}}}
		result, err := topics.ApplyFacts(dir, []topics.FactOp{op}, topics.FactScope{})
		require.NoError(t, err)
		require.Len(t, result.Rejected, 1)
		assert.Equal(t, "lift needs facts from at least 2 topics", result.Rejected[0].Reason)
	})

	t.Run("a source that is not below the target is rejected", func(t *testing.T) {
		dir := seedTree(t)
		seedFacts(t, dir, "tools", "", []topics.Fact{{Text: "Tool.", Sources: []string{appEntry}}}, appOther)
		op := topics.FactOp{Kind: topics.FactLift, Slug: "identity", Text: "T.", From: []topics.FactRef{{Slug: "keycloak", Index: 1}, {Slug: "tools", Index: 1}}}
		result, err := topics.ApplyFacts(dir, []topics.FactOp{op}, topics.FactScope{})
		require.NoError(t, err)
		require.Len(t, result.Rejected, 1)
		assert.Equal(t, "lift source is not below the target topic", result.Rejected[0].Reason)
		assert.Empty(t, factsOf(t, dir, "identity"))
	})

	t.Run("the target itself is not below itself", func(t *testing.T) {
		dir := seedTree(t)
		seedFacts(t, dir, "identity", "", []topics.Fact{{Text: "Own.", Sources: []string{appEntry}}})
		op := topics.FactOp{Kind: topics.FactLift, Slug: "identity", Text: "T.", From: []topics.FactRef{{Slug: "identity", Index: 1}, {Slug: "keycloak", Index: 1}}}
		result, err := topics.ApplyFacts(dir, []topics.FactOp{op}, topics.FactScope{})
		require.NoError(t, err)
		require.Len(t, result.Rejected, 1)
		assert.Equal(t, "lift source is not below the target topic", result.Rejected[0].Reason)
	})

	t.Run("a grandchild counts as below", func(t *testing.T) {
		dir := seedTree(t)
		seedFacts(t, dir, "ldap-tls", "ldap", []topics.Fact{{Text: "TLS.", Sources: []string{appEntry}}}, appOther)
		op := topics.FactOp{Kind: topics.FactLift, Slug: "identity", Text: "T.", From: []topics.FactRef{{Slug: "keycloak", Index: 1}, {Slug: "ldap-tls", Index: 1}}}
		result, err := topics.ApplyFacts(dir, []topics.FactOp{op}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, 1, result.Lifted)
	})

	t.Run("a reference out of range is rejected", func(t *testing.T) {
		dir := seedTree(t)
		op := topics.FactOp{Kind: topics.FactLift, Slug: "identity", Text: "T.", From: []topics.FactRef{{Slug: "keycloak", Index: 1}, {Slug: "ldap", Index: 5}}}
		result, err := topics.ApplyFacts(dir, []topics.FactOp{op}, topics.FactScope{})
		require.NoError(t, err)
		require.Len(t, result.Rejected, 1)
		assert.Equal(t, "fact index out of range", result.Rejected[0].Reason)
	})

	t.Run("a repeated reference is rejected", func(t *testing.T) {
		dir := seedTree(t)
		op := topics.FactOp{Kind: topics.FactLift, Slug: "identity", Text: "T.", From: []topics.FactRef{{Slug: "keycloak", Index: 1}, {Slug: "keycloak", Index: 1}}}
		result, err := topics.ApplyFacts(dir, []topics.FactOp{op}, topics.FactScope{})
		require.NoError(t, err)
		require.Len(t, result.Rejected, 1)
		assert.Equal(t, "fact already changed by this plan", result.Rejected[0].Reason)
	})

	t.Run("a fact already dropped in the plan cannot be lifted", func(t *testing.T) {
		dir := seedTree(t)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{{Kind: topics.FactDrop, Slug: "keycloak", Index: 1}, liftOp}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, 1, result.Dropped)
		assert.Equal(t, 0, result.Lifted)
		require.Len(t, result.Rejected, 1)
		assert.Equal(t, "fact already changed by this plan", result.Rejected[0].Reason)
	})

	t.Run("unknown target and empty text", func(t *testing.T) {
		dir := seedTree(t)
		unknown := liftOp
		unknown.Slug = "ghost"
		empty := liftOp
		empty.Text = ""
		result, err := topics.ApplyFacts(dir, []topics.FactOp{unknown, empty}, topics.FactScope{})
		require.NoError(t, err)
		require.Len(t, result.Rejected, 2)
		assert.Equal(t, "unknown topic", result.Rejected[0].Reason)
		assert.Equal(t, "invalid fact text", result.Rejected[1].Reason)
	})

	t.Run("the target must be in the scope targets", func(t *testing.T) {
		dir := seedTree(t)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{liftOp}, topics.FactScope{Targets: []string{"keycloak"}})
		require.NoError(t, err)
		require.Len(t, result.Rejected, 1)
		assert.Equal(t, "topic not allowed", result.Rejected[0].Reason)
	})
}

func TestApplyFactsSettle(t *testing.T) {
	t.Run("an empty leaf that holds a fact survives", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", []topics.Fact{{Text: "Fact.", Sources: []string{appEntry}}}, appOther)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{{Kind: topics.OpUnlink, Entry: "tokens.md", Slug: "keycloak"}})
		require.NoError(t, err)
		assert.Empty(t, result.Deleted)
		assert.Contains(t, mustLoad(t, dir), "keycloak")
	})

	t.Run("an empty leaf without a fact is still deleted", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", nil, appOther)
		result, err := topics.Apply(dir, "HOME-dev-app", []topics.Op{{Kind: topics.OpUnlink, Entry: "tokens.md", Slug: "keycloak"}})
		require.NoError(t, err)
		assert.Equal(t, []string{"keycloak"}, result.Deleted)
	})

	t.Run("dropping the last fact of an empty leaf deletes the topic", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", []topics.Fact{{Text: "Fact.", Sources: []string{appEntry}}})
		result, err := topics.ApplyFacts(dir, []topics.FactOp{{Kind: topics.FactDrop, Slug: "keycloak", Index: 1}}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, []string{"topics/INDEX.md", "topics/keycloak.md"}, result.Paths)
		assert.NotContains(t, mustLoad(t, dir), "keycloak")
	})

	t.Run("Prune keeps an empty leaf that holds a fact", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", []topics.Fact{{Text: "Fact.", Sources: []string{appEntry}}}, "projects/HOME-dev-app/memory/ghost.md")
		_, err := topics.Prune(dir)
		require.NoError(t, err)
		loaded := mustLoad(t, dir)
		assert.Contains(t, loaded, "keycloak")
		assert.Empty(t, loaded["keycloak"].Entries)
	})
}

func TestApplyFactsPaths(t *testing.T) {
	t.Run("lists only the rewritten files", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", nil, appOther)
		seedFacts(t, dir, "other", "", nil, libEntry)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{{Kind: topics.FactAdd, Slug: "other", Text: "Fact.", Sources: []string{appEntry}}}, topics.FactScope{})
		require.NoError(t, err)
		assert.Equal(t, []string{"topics/other.md"}, result.Paths)
		assert.True(t, result.Changed())
	})

	t.Run("a rejected plan writes nothing and keeps an empty non-nil slices", func(t *testing.T) {
		dir := workTree(t)
		seedFacts(t, dir, "keycloak", "", nil, appOther)
		result, err := topics.ApplyFacts(dir, []topics.FactOp{{Kind: topics.FactDrop, Slug: "keycloak", Index: 1}}, topics.FactScope{})
		require.NoError(t, err)
		assert.NotNil(t, result.Paths)
		assert.Empty(t, result.Paths)
		assert.NotNil(t, result.Rejected)
	})

	t.Run("no ops on a missing topics dir", func(t *testing.T) {
		result, err := topics.ApplyFacts(t.TempDir(), nil, topics.FactScope{})
		require.NoError(t, err)
		assert.False(t, result.Changed())
		assert.Empty(t, result.Rejected)
	})

	t.Run("unreadable work tree fails", func(t *testing.T) {
		_, err := topics.ApplyFacts(t.TempDir()+"/missing", nil, topics.FactScope{})
		require.Error(t, err)
	})
}

func TestFactResultSummary(t *testing.T) {
	t.Run("renders counts", func(t *testing.T) {
		result := topics.FactResult{Added: 4, Sourced: 3, Replaced: 2, Dropped: 1, Lifted: 5}
		assert.Equal(t, "facts: 4 added, 3 sourced, 2 replaced, 1 dropped, 5 lifted", result.Summary())
	})
}

func TestFactResultChanged(t *testing.T) {
	t.Run("false without paths and true with", func(t *testing.T) {
		assert.False(t, topics.FactResult{}.Changed())
		assert.True(t, topics.FactResult{Paths: []string{"topics/a.md"}}.Changed())
	})
}
