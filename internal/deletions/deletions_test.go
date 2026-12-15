package deletions_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/deletions"
	"claude-memory-sync/internal/domain"
)

var (
	t1 = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	t2 = time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	t3 = time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
)

func fileOf(records ...deletions.Record) deletions.File {
	return deletions.File{Version: deletions.FormatVersion, Deleted: records}
}

func TestParse(t *testing.T) {
	t.Run("empty input", func(t *testing.T) {
		f, err := deletions.Parse(nil)
		require.NoError(t, err)
		assert.Equal(t, deletions.FormatVersion, f.Version)
		assert.NotNil(t, f.Deleted)
		assert.Empty(t, f.Deleted)
	})

	t.Run("whitespace input", func(t *testing.T) {
		f, err := deletions.Parse([]byte(" \n"))
		require.NoError(t, err)
		assert.NotNil(t, f.Deleted)
	})

	t.Run("valid file", func(t *testing.T) {
		f, err := deletions.Parse([]byte(`{"version":1,"deleted":[{"path":"a/b.md","at":"2026-01-02T03:04:05Z"}]}`))
		require.NoError(t, err)
		require.Len(t, f.Deleted, 1)
		assert.Equal(t, "a/b.md", f.Deleted[0].Path)
		assert.True(t, f.Deleted[0].At.Equal(t1))
	})

	t.Run("missing deleted is empty slice", func(t *testing.T) {
		f, err := deletions.Parse([]byte(`{"version":1}`))
		require.NoError(t, err)
		assert.NotNil(t, f.Deleted)
	})

	t.Run("not json", func(t *testing.T) {
		_, err := deletions.Parse([]byte("nope"))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("unknown field", func(t *testing.T) {
		_, err := deletions.Parse([]byte(`{"version":1,"deleted":[],"extra":true}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("trailing data", func(t *testing.T) {
		_, err := deletions.Parse([]byte(`{"version":1,"deleted":[]} {}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("wrong version", func(t *testing.T) {
		_, err := deletions.Parse([]byte(`{"version":2,"deleted":[]}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("oversize", func(t *testing.T) {
		data := []byte(`{"version":1,"deleted":[]}` + strings.Repeat(" ", deletions.MaxSize))
		_, err := deletions.Parse(data)
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("absolute path", func(t *testing.T) {
		_, err := deletions.Parse([]byte(`{"version":1,"deleted":[{"path":"/a.md","at":"2026-01-02T03:04:05Z"}]}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("parent path", func(t *testing.T) {
		_, err := deletions.Parse([]byte(`{"version":1,"deleted":[{"path":"../a.md","at":"2026-01-02T03:04:05Z"}]}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("empty path", func(t *testing.T) {
		_, err := deletions.Parse([]byte(`{"version":1,"deleted":[{"path":"","at":"2026-01-02T03:04:05Z"}]}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("dot path", func(t *testing.T) {
		_, err := deletions.Parse([]byte(`{"version":1,"deleted":[{"path":".","at":"2026-01-02T03:04:05Z"}]}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("zero time", func(t *testing.T) {
		_, err := deletions.Parse([]byte(`{"version":1,"deleted":[{"path":"a.md","at":"0001-01-01T00:00:00Z"}]}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("missing time", func(t *testing.T) {
		_, err := deletions.Parse([]byte(`{"version":1,"deleted":[{"path":"a.md"}]}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("duplicate path", func(t *testing.T) {
		_, err := deletions.Parse([]byte(`{"version":1,"deleted":[{"path":"a.md","at":"2026-01-02T03:04:05Z"},{"path":"a.md","at":"2026-02-03T04:05:06Z"}]}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestMarshal(t *testing.T) {
	t.Run("empty is an array", func(t *testing.T) {
		data, err := deletions.File{Version: deletions.FormatVersion}.Marshal()
		require.NoError(t, err)
		assert.Contains(t, string(data), `"deleted": []`)
	})

	t.Run("indented with trailing newline", func(t *testing.T) {
		data, err := fileOf(deletions.Record{Path: "a.md", At: t1}).Marshal()
		require.NoError(t, err)
		assert.JSONEq(t, `{"version":1,"deleted":[{"path":"a.md","at":"2026-01-02T03:04:05Z"}]}`, string(data))
		assert.Contains(t, string(data), "{\n  \"version\": 1,\n  \"deleted\": [\n    {\n")
		assert.True(t, strings.HasSuffix(string(data), "}\n"))
	})

	t.Run("sorted by path", func(t *testing.T) {
		f := fileOf(deletions.Record{Path: "b.md", At: t1}, deletions.Record{Path: "a.md", At: t2})
		data, err := f.Marshal()
		require.NoError(t, err)
		assert.Less(t, strings.Index(string(data), "a.md"), strings.Index(string(data), "b.md"))
		assert.Equal(t, "b.md", f.Deleted[0].Path)
	})

	t.Run("time in UTC", func(t *testing.T) {
		zone := time.FixedZone("plus2", 2*60*60)
		data, err := fileOf(deletions.Record{Path: "a.md", At: t1.In(zone)}).Marshal()
		require.NoError(t, err)
		assert.Contains(t, string(data), `"2026-01-02T03:04:05Z"`)
	})

	t.Run("round trip", func(t *testing.T) {
		f := fileOf(deletions.Record{Path: "b.md", At: t2}, deletions.Record{Path: "a/c.md", At: t1})
		data, err := f.Marshal()
		require.NoError(t, err)
		parsed, err := deletions.Parse(data)
		require.NoError(t, err)
		assert.Equal(t, fileOf(deletions.Record{Path: "a/c.md", At: t1}, deletions.Record{Path: "b.md", At: t2}), parsed)
	})
}

func TestAdd(t *testing.T) {
	t.Run("new path", func(t *testing.T) {
		f := fileOf(deletions.Record{Path: "a.md", At: t1}).Add([]string{"b.md"}, t2)
		assert.Equal(t, []deletions.Record{{Path: "a.md", At: t1}, {Path: "b.md", At: t2}}, f.Deleted)
	})

	t.Run("replaces time", func(t *testing.T) {
		f := fileOf(deletions.Record{Path: "a.md", At: t1}).Add([]string{"a.md"}, t2)
		assert.Equal(t, []deletions.Record{{Path: "a.md", At: t2}}, f.Deleted)
	})

	t.Run("receiver unchanged", func(t *testing.T) {
		base := fileOf(deletions.Record{Path: "a.md", At: t1})
		base.Add([]string{"a.md", "b.md"}, t2)
		assert.Equal(t, []deletions.Record{{Path: "a.md", At: t1}}, base.Deleted)
	})

	t.Run("not nil on empty", func(t *testing.T) {
		f := deletions.File{Version: deletions.FormatVersion}.Add(nil, t1)
		assert.NotNil(t, f.Deleted)
	})

	t.Run("no aliasing", func(t *testing.T) {
		backing := make([]deletions.Record, 1, 4)
		backing[0] = deletions.Record{Path: "a.md", At: t1}
		f := fileOf(backing...).Add([]string{"b.md"}, t2)
		f.Deleted[0].Path = "changed.md"
		assert.Equal(t, "a.md", backing[0].Path)
		assert.Equal(t, deletions.Record{}, backing[:2][1])
	})
}

func TestWithout(t *testing.T) {
	t.Run("removes listed paths", func(t *testing.T) {
		f := fileOf(deletions.Record{Path: "a.md", At: t1}, deletions.Record{Path: "b.md", At: t2}).Without([]string{"a.md", "missing.md"})
		assert.Equal(t, []deletions.Record{{Path: "b.md", At: t2}}, f.Deleted)
	})

	t.Run("receiver unchanged", func(t *testing.T) {
		base := fileOf(deletions.Record{Path: "a.md", At: t1})
		base.Without([]string{"a.md"})
		assert.Len(t, base.Deleted, 1)
	})

	t.Run("not nil when all removed", func(t *testing.T) {
		f := fileOf(deletions.Record{Path: "a.md", At: t1}).Without([]string{"a.md"})
		assert.NotNil(t, f.Deleted)
		assert.Empty(t, f.Deleted)
	})

	t.Run("no aliasing", func(t *testing.T) {
		base := fileOf(deletions.Record{Path: "a.md", At: t1})
		f := base.Without(nil)
		f.Deleted[0].Path = "changed.md"
		assert.Equal(t, "a.md", base.Deleted[0].Path)
	})
}

func TestPrune(t *testing.T) {
	f := fileOf(
		deletions.Record{Path: "old.md", At: t1},
		deletions.Record{Path: "edge.md", At: t2},
		deletions.Record{Path: "new.md", At: t3},
	)

	t.Run("drops older records", func(t *testing.T) {
		assert.Equal(t, []deletions.Record{{Path: "edge.md", At: t2}, {Path: "new.md", At: t3}}, f.Prune(t2).Deleted)
	})

	t.Run("record at boundary is kept", func(t *testing.T) {
		assert.Contains(t, f.Prune(t2).Deleted, deletions.Record{Path: "edge.md", At: t2})
	})

	t.Run("not nil when all pruned", func(t *testing.T) {
		pruned := f.Prune(t3.Add(time.Second))
		assert.NotNil(t, pruned.Deleted)
		assert.Empty(t, pruned.Deleted)
	})

	t.Run("receiver unchanged", func(t *testing.T) {
		f.Prune(t3)
		assert.Len(t, f.Deleted, 3)
	})

	t.Run("no aliasing", func(t *testing.T) {
		pruned := f.Prune(t1)
		pruned.Deleted[0].Path = "changed.md"
		assert.Equal(t, "old.md", f.Deleted[0].Path)
	})
}

func TestAdded(t *testing.T) {
	base := fileOf(deletions.Record{Path: "same.md", At: t1}, deletions.Record{Path: "changed.md", At: t1}, deletions.Record{Path: "gone.md", At: t1})

	t.Run("new path", func(t *testing.T) {
		head := fileOf(deletions.Record{Path: "new.md", At: t2})
		assert.Equal(t, []deletions.Record{{Path: "new.md", At: t2}}, deletions.Added(base, head))
	})

	t.Run("changed time", func(t *testing.T) {
		head := fileOf(deletions.Record{Path: "changed.md", At: t2})
		assert.Equal(t, []deletions.Record{{Path: "changed.md", At: t2}}, deletions.Added(base, head))
	})

	t.Run("unchanged is not reported", func(t *testing.T) {
		head := fileOf(deletions.Record{Path: "same.md", At: t1})
		added := deletions.Added(base, head)
		assert.NotNil(t, added)
		assert.Empty(t, added)
	})

	t.Run("removed in head is not reported", func(t *testing.T) {
		assert.Empty(t, deletions.Added(base, fileOf()))
	})

	t.Run("sorted by path", func(t *testing.T) {
		head := fileOf(deletions.Record{Path: "z.md", At: t2}, deletions.Record{Path: "a.md", At: t2})
		assert.Equal(t, []deletions.Record{{Path: "a.md", At: t2}, {Path: "z.md", At: t2}}, deletions.Added(base, head))
	})

	t.Run("no aliasing", func(t *testing.T) {
		head := fileOf(deletions.Record{Path: "new.md", At: t2})
		added := deletions.Added(deletions.File{}, head)
		added[0].Path = "changed.md"
		assert.Equal(t, "new.md", head.Deleted[0].Path)
	})
}
