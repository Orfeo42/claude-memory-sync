package storelinks

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewIndex(t *testing.T) {
	t.Run("no entries resolve nothing", func(t *testing.T) {
		ids, cross := NewIndex(nil).Resolve("alpha-project", "a")

		assert.Empty(t, ids)
		assert.True(t, cross)
	})

	t.Run("entry is found by name and by stem", func(t *testing.T) {
		index := NewIndex([]Entry{{ID: "one", Name: "long-name", Stem: "a"}})

		byName, _ := index.Resolve("", "long-name")
		byStem, _ := index.Resolve("", "a")

		assert.Equal(t, []string{"one"}, byName)
		assert.Equal(t, []string{"one"}, byStem)
	})

	t.Run("projects are searched in sorted order", func(t *testing.T) {
		index := NewIndex([]Entry{
			{ID: "two", Project: "beta-project", Name: "a", Stem: "a"},
			{ID: "one", Project: "alpha-project", Name: "a", Stem: "a"},
		})

		ids, _ := index.Resolve("", "a")

		assert.Equal(t, []string{"one", "two"}, ids)
	})
}

func TestIndexResolve(t *testing.T) {
	index := NewIndex([]Entry{
		{ID: "alpha", Project: "alpha-project", Name: "a", Stem: "a"},
		{ID: "beta", Project: "beta-project", Name: "a", Stem: "a"},
		{ID: "global", Name: "g", Stem: "g"},
		{ID: "beta-g", Project: "beta-project", Name: "g", Stem: "g"},
		{ID: "by-name", Name: "n", Stem: "x"},
		{ID: "by-stem", Name: "y", Stem: "n"},
	})

	t.Run("own project wins", func(t *testing.T) {
		ids, cross := index.Resolve("alpha-project", "a")

		assert.Equal(t, []string{"alpha"}, ids)
		assert.False(t, cross)
	})

	t.Run("global wins over another project", func(t *testing.T) {
		ids, cross := index.Resolve("alpha-project", "g")

		assert.Equal(t, []string{"global"}, ids)
		assert.False(t, cross)
	})

	t.Run("other projects are cross", func(t *testing.T) {
		ids, cross := index.Resolve("", "a")

		assert.Equal(t, []string{"alpha", "beta"}, ids)
		assert.True(t, cross)
	})

	t.Run("name wins over stem", func(t *testing.T) {
		ids, _ := index.Resolve("", "n")

		assert.Equal(t, []string{"by-name"}, ids)
	})

	t.Run("unknown slug", func(t *testing.T) {
		ids, cross := index.Resolve("alpha-project", "missing")

		assert.Empty(t, ids)
		assert.True(t, cross)
	})
}
