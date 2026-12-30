package tooladapter_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/tooladapter"
)

type fakeAdapter struct {
	tool     string
	reserved string
}

func (f fakeAdapter) Tool() string { return f.tool }

func (fakeAdapter) ToKnowledge(tooladapter.File) ([]tooladapter.Entry, error) { return nil, nil }

func (fakeAdapter) FromKnowledge([]tooladapter.Entry) ([]tooladapter.File, error) { return nil, nil }

func (fakeAdapter) ToKnowledgePath(string) (string, bool) { return "", false }

func (fakeAdapter) FromKnowledgePath(string) (string, bool) { return "", false }

func (f fakeAdapter) ReservesNoteFile(file string) bool { return file == f.reserved }

func (fakeAdapter) DerivedFile(string) (tooladapter.File, bool)         { return tooladapter.File{}, false }
func (fakeAdapter) DerivedFiles([]tooladapter.Entry) []tooladapter.File { return nil }

func TestRegistryFor(t *testing.T) {
	registry := tooladapter.NewRegistry(fakeAdapter{tool: "alpha"}, fakeAdapter{tool: "beta"})
	t.Run("finds by tool name", func(t *testing.T) {
		adapter, ok := registry.For("beta")
		require.True(t, ok)
		require.Equal(t, "beta", adapter.Tool())
	})
	t.Run("unknown kind", func(t *testing.T) {
		_, ok := registry.For("gamma")
		require.False(t, ok)
	})
	t.Run("empty registry", func(t *testing.T) {
		_, ok := tooladapter.NewRegistry().For("alpha")
		require.False(t, ok)
	})
	t.Run("first adapter wins on equal tool names", func(t *testing.T) {
		duplicated := tooladapter.NewRegistry(fakeAdapter{tool: "alpha", reserved: "first"}, fakeAdapter{tool: "alpha", reserved: "second"})
		adapter, ok := duplicated.For("alpha")
		require.True(t, ok)
		require.True(t, adapter.ReservesNoteFile("first"))
		require.False(t, adapter.ReservesNoteFile("second"))
	})
}

func TestRegistryAdapters(t *testing.T) {
	t.Run("registration order", func(t *testing.T) {
		registry := tooladapter.NewRegistry(fakeAdapter{tool: "beta"}, fakeAdapter{tool: "alpha"})
		adapters := registry.Adapters()
		require.Len(t, adapters, 2)
		require.Equal(t, "beta", adapters[0].Tool())
		require.Equal(t, "alpha", adapters[1].Tool())
	})
	t.Run("returns a copy", func(t *testing.T) {
		registry := tooladapter.NewRegistry(fakeAdapter{tool: "alpha"})
		registry.Adapters()[0] = fakeAdapter{tool: "other"}
		require.Equal(t, "alpha", registry.Adapters()[0].Tool())
	})
	t.Run("input slice changes do not leak in", func(t *testing.T) {
		input := []tooladapter.Adapter{fakeAdapter{tool: "alpha"}}
		registry := tooladapter.NewRegistry(input...)
		input[0] = fakeAdapter{tool: "other"}
		require.Equal(t, "alpha", registry.Adapters()[0].Tool())
	})
}

func TestRegistryReservesNoteFile(t *testing.T) {
	registry := tooladapter.NewRegistry(fakeAdapter{tool: "alpha", reserved: "A.md"}, fakeAdapter{tool: "beta", reserved: "B.md"})
	t.Run("reserved by the first", func(t *testing.T) {
		require.True(t, registry.ReservesNoteFile("A.md"))
	})
	t.Run("reserved by the second", func(t *testing.T) {
		require.True(t, registry.ReservesNoteFile("B.md"))
	})
	t.Run("reserved by none", func(t *testing.T) {
		require.False(t, registry.ReservesNoteFile("C.md"))
	})
	t.Run("empty registry", func(t *testing.T) {
		require.False(t, tooladapter.NewRegistry().ReservesNoteFile("A.md"))
	})
}
