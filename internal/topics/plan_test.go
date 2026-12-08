package topics_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/topics"
)

func TestParsePlan(t *testing.T) {
	t.Run("NOTHING alone", func(t *testing.T) {
		plan, err := topics.ParsePlan(strings.NewReader("NOTHING\n"))
		require.NoError(t, err)
		assert.True(t, plan.Nothing)
		assert.Empty(t, plan.Ops)
	})

	t.Run("topic block collapses the description to one line", func(t *testing.T) {
		plan, err := topics.ParsePlan(strings.NewReader("===TOPIC: keycloak===\nKeycloak realms,\n  clients and tokens  \n===END===\n"))
		require.NoError(t, err)
		assert.False(t, plan.Nothing)
		assert.Equal(t, []topics.Op{{Kind: topics.OpTopic, Slug: "keycloak", Description: "Keycloak realms, clients and tokens"}}, plan.Ops)
	})

	t.Run("link and unlink", func(t *testing.T) {
		plan, err := topics.ParsePlan(strings.NewReader("===LINK: x.md => keycloak===\n===UNLINK: y.md => go===\n"))
		require.NoError(t, err)
		assert.Equal(t, []topics.Op{
			{Kind: topics.OpLink, Entry: "x.md", Slug: "keycloak"},
			{Kind: topics.OpUnlink, Entry: "y.md", Slug: "go"},
		}, plan.Ops)
	})

	t.Run("merge with several sources", func(t *testing.T) {
		plan, err := topics.ParsePlan(strings.NewReader("===TOPIC-MERGE: keycloak <= kc, auth===\n"))
		require.NoError(t, err)
		assert.Equal(t, []topics.Op{{Kind: topics.OpMerge, Slug: "keycloak", From: []string{"kc", "auth"}}}, plan.Ops)
	})

	t.Run("parent and none", func(t *testing.T) {
		plan, err := topics.ParsePlan(strings.NewReader("===TOPIC-PARENT: keycloak => identity===\n===TOPIC-PARENT: go => none===\n"))
		require.NoError(t, err)
		assert.Equal(t, []topics.Op{
			{Kind: topics.OpParent, Slug: "keycloak", Parent: "identity"},
			{Kind: topics.OpParent, Slug: "go"},
		}, plan.Ops)
	})

	t.Run("relink", func(t *testing.T) {
		plan, err := topics.ParsePlan(strings.NewReader("===RELINK: " + appEntry + " : auth => keycloak===\n"))
		require.NoError(t, err)
		assert.Equal(t, []topics.Op{{Kind: topics.OpRelink, Entry: appEntry, From: []string{"auth"}, Slug: "keycloak"}}, plan.Ops)
	})

	t.Run("NOTHING with ops is not nothing", func(t *testing.T) {
		plan, err := topics.ParsePlan(strings.NewReader("NOTHING\n===LINK: x.md => go===\n"))
		require.NoError(t, err)
		assert.False(t, plan.Nothing)
	})

	t.Run("unknown lines are ignored", func(t *testing.T) {
		plan, err := topics.ParsePlan(strings.NewReader("some chatter\n===LINK: x.md => go===\n"))
		require.NoError(t, err)
		assert.Len(t, plan.Ops, 1)
	})

	t.Run("unterminated block", func(t *testing.T) {
		_, err := topics.ParsePlan(strings.NewReader("===TOPIC: go===\ntext\n"))
		require.ErrorIs(t, err, topics.ErrUnterminatedBlock)
	})

	t.Run("marker without closing suffix", func(t *testing.T) {
		_, err := topics.ParsePlan(strings.NewReader("===LINK: x.md => go\n"))
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("link without target", func(t *testing.T) {
		_, err := topics.ParsePlan(strings.NewReader("===LINK: x.md===\n"))
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("empty topic slug", func(t *testing.T) {
		_, err := topics.ParsePlan(strings.NewReader("===TOPIC: ===\n"))
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("merge without sources", func(t *testing.T) {
		_, err := topics.ParsePlan(strings.NewReader("===TOPIC-MERGE: keycloak===\n"))
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("merge with empty source", func(t *testing.T) {
		_, err := topics.ParsePlan(strings.NewReader("===TOPIC-MERGE: keycloak <= a,===\n"))
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("parent without parent", func(t *testing.T) {
		_, err := topics.ParsePlan(strings.NewReader("===TOPIC-PARENT: go===\n"))
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("relink without source", func(t *testing.T) {
		_, err := topics.ParsePlan(strings.NewReader("===RELINK: " + appEntry + " => go===\n"))
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})
}

func TestParsePlanRelations(t *testing.T) {
	t.Run("relate takes the reason line", func(t *testing.T) {
		plan, err := topics.ParsePlan(strings.NewReader("===RELATE: keycloak <=> terraform===\nrealms are\n  Terraform resources\n===END===\n"))
		require.NoError(t, err)
		assert.Equal(t, []topics.Op{{Kind: topics.OpRelate, Slug: "keycloak", From: []string{"terraform"}, Reason: "realms are Terraform resources"}}, plan.Ops)
	})

	t.Run("unrelate is a single line", func(t *testing.T) {
		plan, err := topics.ParsePlan(strings.NewReader("===UNRELATE: keycloak <=> terraform===\n"))
		require.NoError(t, err)
		assert.Equal(t, []topics.Op{{Kind: topics.OpUnrelate, Slug: "keycloak", From: []string{"terraform"}}}, plan.Ops)
	})

	t.Run("relate without end is unterminated", func(t *testing.T) {
		_, err := topics.ParsePlan(strings.NewReader("===RELATE: a <=> b===\nwhy\n"))
		require.ErrorIs(t, err, topics.ErrUnterminatedBlock)
	})

	t.Run("relate without the second topic is malformed", func(t *testing.T) {
		_, err := topics.ParsePlan(strings.NewReader("===RELATE: a===\nwhy\n===END===\n"))
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})

	t.Run("unrelate with an empty side is malformed", func(t *testing.T) {
		_, err := topics.ParsePlan(strings.NewReader("===UNRELATE: a <=> ===\n"))
		require.ErrorIs(t, err, topics.ErrMalformedMarker)
	})
}
