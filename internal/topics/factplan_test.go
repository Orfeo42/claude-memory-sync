package topics_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/topics"
)

func TestParseFactPlan(t *testing.T) {
	t.Run("NOTHING alone", func(t *testing.T) {
		ops, err := topics.ParseFactPlan("NOTHING\n")
		require.NoError(t, err)
		assert.Empty(t, ops)
	})

	t.Run("empty text", func(t *testing.T) {
		ops, err := topics.ParseFactPlan("")
		require.NoError(t, err)
		assert.Empty(t, ops)
	})

	t.Run("fact block joins the text and reads the sources line", func(t *testing.T) {
		ops, err := topics.ParseFactPlan("===FACT: keycloak===\nA client needs\n  a role grant.\nsources: " + appEntry + ", " + libEntry + "\n===END===\n")
		require.NoError(t, err)
		assert.Equal(t, []topics.FactOp{{Kind: topics.FactAdd, Slug: "keycloak", Text: "A client needs a role grant.", Sources: []string{appEntry, libEntry}}}, ops)
	})

	t.Run("source marker", func(t *testing.T) {
		ops, err := topics.ParseFactPlan("===FACT-SOURCE: keycloak#2 <= " + appEntry + ", " + libEntry + "===\n")
		require.NoError(t, err)
		assert.Equal(t, []topics.FactOp{{Kind: topics.FactSource, Slug: "keycloak", Index: 2, Sources: []string{appEntry, libEntry}}}, ops)
	})

	t.Run("replace block with sources", func(t *testing.T) {
		ops, err := topics.ParseFactPlan("===FACT-REPLACE: keycloak#1===\nNew text.\nsources: " + appEntry + "\n===END===\n")
		require.NoError(t, err)
		assert.Equal(t, []topics.FactOp{{Kind: topics.FactReplace, Slug: "keycloak", Index: 1, Text: "New text.", Sources: []string{appEntry}}}, ops)
	})

	t.Run("replace block without sources", func(t *testing.T) {
		ops, err := topics.ParseFactPlan("===FACT-REPLACE: keycloak#1===\nNew text.\n===END===\n")
		require.NoError(t, err)
		assert.Equal(t, []topics.FactOp{{Kind: topics.FactReplace, Slug: "keycloak", Index: 1, Text: "New text."}}, ops)
	})

	t.Run("drop marker", func(t *testing.T) {
		ops, err := topics.ParseFactPlan("===FACT-DROP: keycloak#3===\n")
		require.NoError(t, err)
		assert.Equal(t, []topics.FactOp{{Kind: topics.FactDrop, Slug: "keycloak", Index: 3}}, ops)
	})

	t.Run("lift block", func(t *testing.T) {
		ops, err := topics.ParseFactPlan("===FACT-LIFT: identity <= keycloak#1, ldap#2===\nGeneral\nfact.\n===END===\n")
		require.NoError(t, err)
		assert.Equal(t, []topics.FactOp{{
			Kind: topics.FactLift, Slug: "identity", Text: "General fact.",
			From: []topics.FactRef{{Slug: "keycloak", Index: 1}, {Slug: "ldap", Index: 2}},
		}}, ops)
	})

	t.Run("several blocks in order with blank lines", func(t *testing.T) {
		ops, err := topics.ParseFactPlan("===FACT-DROP: a#1===\n\n===FACT: b===\nText.\nsources: " + appEntry + "\n\n===END===\n\n===FACT-DROP: c#2===\n")
		require.NoError(t, err)
		require.Len(t, ops, 3)
		assert.Equal(t, topics.FactDrop, ops[0].Kind)
		assert.Equal(t, "Text.", ops[1].Text)
		assert.Equal(t, "c", ops[2].Slug)
	})

	t.Run("NOTHING next to ops is ignored", func(t *testing.T) {
		ops, err := topics.ParseFactPlan("NOTHING\n===FACT-DROP: a#1===\n")
		require.NoError(t, err)
		assert.Len(t, ops, 1)
	})
}

func TestParseFactPlanErrors(t *testing.T) {
	t.Run("text outside a block", func(t *testing.T) {
		_, err := topics.ParseFactPlan("chatter\n")
		require.ErrorIs(t, err, topics.ErrStrayText)
	})

	t.Run("unknown marker", func(t *testing.T) {
		_, err := topics.ParseFactPlan("===FACTS: a===\n")
		require.ErrorIs(t, err, topics.ErrUnknownMarker)
	})

	t.Run("stray end marker", func(t *testing.T) {
		_, err := topics.ParseFactPlan("===END===\n")
		require.ErrorIs(t, err, topics.ErrUnknownMarker)
	})

	t.Run("missing end marker", func(t *testing.T) {
		_, err := topics.ParseFactPlan("===FACT: a===\nText.\nsources: " + appEntry + "\n")
		require.ErrorIs(t, err, topics.ErrUnterminatedBlock)
	})

	t.Run("fact without sources line", func(t *testing.T) {
		_, err := topics.ParseFactPlan("===FACT: a===\nText.\n===END===\n")
		require.ErrorIs(t, err, topics.ErrMissingSources)
	})

	t.Run("empty sources item", func(t *testing.T) {
		_, err := topics.ParseFactPlan("===FACT: a===\nText.\nsources: " + appEntry + ",\n===END===\n")
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("marker without closing suffix", func(t *testing.T) {
		_, err := topics.ParseFactPlan("===FACT-DROP: a#1\n")
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("fact with empty slug", func(t *testing.T) {
		_, err := topics.ParseFactPlan("===FACT: ===\n")
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("drop without index", func(t *testing.T) {
		_, err := topics.ParseFactPlan("===FACT-DROP: a===\n")
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("drop with non numeric index", func(t *testing.T) {
		_, err := topics.ParseFactPlan("===FACT-DROP: a#x===\n")
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("drop with zero index", func(t *testing.T) {
		_, err := topics.ParseFactPlan("===FACT-DROP: a#0===\n")
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("replace with empty slug", func(t *testing.T) {
		_, err := topics.ParseFactPlan("===FACT-REPLACE: #1===\nText.\n===END===\n")
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("source without sources", func(t *testing.T) {
		_, err := topics.ParseFactPlan("===FACT-SOURCE: a#1===\n")
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("source with bad index", func(t *testing.T) {
		_, err := topics.ParseFactPlan("===FACT-SOURCE: a#z <= " + appEntry + "===\n")
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("source with empty item", func(t *testing.T) {
		_, err := topics.ParseFactPlan("===FACT-SOURCE: a#1 <= " + appEntry + ",===\n")
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("lift without from", func(t *testing.T) {
		_, err := topics.ParseFactPlan("===FACT-LIFT: identity===\nText.\n===END===\n")
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("lift with bad reference", func(t *testing.T) {
		_, err := topics.ParseFactPlan("===FACT-LIFT: identity <= a#1, b===\nText.\n===END===\n")
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("lift with empty target", func(t *testing.T) {
		_, err := topics.ParseFactPlan("===FACT-LIFT: <= a#1, b#1===\nText.\n===END===\n")
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})
}
