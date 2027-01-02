package flowcheck

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
)

func TestMemoryPipeline(t *testing.T) {
	t.Run("lists created proposals by status", func(t *testing.T) {
		store := &memoryPipeline{}
		_, err := store.Create(t.Context(), client.CreateRequest{Reason: "why", Files: []pipeline.File{{TargetPath: "a"}}})
		require.NoError(t, err)
		pending, applied := pipeline.StatusPending, pipeline.StatusApplied

		found, err := store.List(t.Context(), client.ListParams{Status: &pending})
		require.NoError(t, err)
		none, err := store.List(t.Context(), client.ListParams{Status: &applied})
		require.NoError(t, err)

		assert.Len(t, found, 1)
		assert.Empty(t, none)
		assert.Equal(t, []Proposal{{Reason: "why", Targets: []string{"a"}}}, store.created())
	})

	t.Run("claim is not available", func(t *testing.T) {
		_, err := (&memoryPipeline{}).Claim(t.Context(), "w", 1)

		require.ErrorIs(t, err, domain.ErrInternal)
	})
}

func TestMemorySessions(t *testing.T) {
	sessions := newMemorySessions([]Session{{Project: "p"}, {Project: "p"}})

	t.Run("each session has its own key", func(t *testing.T) {
		refs, err := sessions.Logs(t.Context())

		require.NoError(t, err)
		require.Len(t, refs, 2)
		assert.NotEqual(t, refs[0].Key, refs[1].Key)
	})

	t.Run("no session counts as deleted", func(t *testing.T) {
		got, err := sessions.Deleted(extractstore.Key{})

		require.NoError(t, err)
		assert.False(t, got)
	})

	t.Run("there are no deleted keys", func(t *testing.T) {
		got, err := sessions.DeletedKeys(t.Context())

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("unknown key", func(t *testing.T) {
		_, err := sessions.ReadLog(t.Context(), extractstore.LogRef{Log: extractstore.MainLog})

		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}
