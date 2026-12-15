package dream

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/layout"
)

func TestParse(t *testing.T) {
	t.Run("merge block", func(t *testing.T) {
		plan, err := Parse(strings.NewReader("===MERGE: keep.md <= a.md, b.md===  \nline one\nline two\n===END===\n"))
		require.NoError(t, err)
		assert.Equal(t, []Change{{Kind: KindMerge, File: "keep.md", From: []string{"a.md", "b.md"}, Content: []byte("line one\nline two\n")}}, plan.Changes)
		assert.False(t, plan.Nothing)
	})

	t.Run("move", func(t *testing.T) {
		plan, err := Parse(strings.NewReader("===MOVE: x.md => HOME-dev-lib===\n"))
		require.NoError(t, err)
		assert.Equal(t, []Change{{Kind: KindMove, File: "x.md", Target: "HOME-dev-lib"}}, plan.Changes)
	})

	t.Run("archive superseded", func(t *testing.T) {
		plan, err := Parse(strings.NewReader("===ARCHIVE: y.md superseded z.md===\n"))
		require.NoError(t, err)
		assert.Equal(t, []Change{{Kind: KindArchive, File: "y.md", Reason: archive.ReasonSuperseded, Ref: "z.md"}}, plan.Changes)
	})

	t.Run("archive expired", func(t *testing.T) {
		plan, err := Parse(strings.NewReader("===ARCHIVE: y.md expired===\n"))
		require.NoError(t, err)
		assert.Equal(t, []Change{{Kind: KindArchive, File: "y.md", Reason: archive.ReasonExpired}}, plan.Changes)
	})

	t.Run("archive lifted", func(t *testing.T) {
		plan, err := Parse(strings.NewReader("===ARCHIVE: y.md lifted " + layout.Rule("some-rule.md") + "===\n"))
		require.NoError(t, err)
		assert.Equal(t, []Change{{Kind: KindArchive, File: "y.md", Reason: archive.ReasonLifted, Ref: layout.Rule("some-rule.md")}}, plan.Changes)
	})

	t.Run("merge into block", func(t *testing.T) {
		plan, err := Parse(strings.NewReader("===MERGE-INTO: x.md => HOME-dev-lib===\nline one\n===END===\n"))
		require.NoError(t, err)
		assert.Equal(t, []Change{{Kind: KindMergeInto, File: "x.md", Target: "HOME-dev-lib", Content: []byte("line one\n")}}, plan.Changes)
	})

	t.Run("merge and merge into blocks in one plan", func(t *testing.T) {
		plan, err := Parse(strings.NewReader("===MERGE: keep.md <= a.md===\none\n===END===\n===MERGE-INTO: x.md => HOME-dev-lib===\ntwo\n===END===\n"))
		require.NoError(t, err)
		assert.Equal(t, []Change{
			{Kind: KindMerge, File: "keep.md", From: []string{"a.md"}, Content: []byte("one\n")},
			{Kind: KindMergeInto, File: "x.md", Target: "HOME-dev-lib", Content: []byte("two\n")},
		}, plan.Changes)
	})

	t.Run("merge into without arrow", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===MERGE-INTO: x.md HOME-dev-lib===\nbody\n===END===\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})

	t.Run("merge into with empty file", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===MERGE-INTO:  => HOME-dev-lib===\nbody\n===END===\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})

	t.Run("merge into with empty target", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===MERGE-INTO: x.md => ===\nbody\n===END===\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})

	t.Run("merge into without suffix", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===MERGE-INTO: x.md => HOME-dev-lib\nbody\n===END===\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})

	t.Run("merge into unterminated", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===MERGE-INTO: x.md => HOME-dev-lib===\nbody\n"))
		require.ErrorIs(t, err, ErrUnterminatedBlock)
	})

	t.Run("nothing", func(t *testing.T) {
		plan, err := Parse(strings.NewReader("thinking\nNOTHING\n"))
		require.NoError(t, err)
		assert.True(t, plan.Nothing)
		assert.Empty(t, plan.Changes)
	})

	t.Run("nothing ignored when changes exist", func(t *testing.T) {
		plan, err := Parse(strings.NewReader("NOTHING\n===MOVE: x.md => HOME-dev-lib===\n"))
		require.NoError(t, err)
		assert.False(t, plan.Nothing)
		assert.Len(t, plan.Changes, 1)
	})

	t.Run("unterminated block", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===MERGE: keep.md <= a.md===\nbody\n"))
		require.ErrorIs(t, err, ErrUnterminatedBlock)
	})

	t.Run("merge without arrow", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===MERGE: keep.md a.md===\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})

	t.Run("merge with empty keep", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===MERGE:  <= a.md===\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})

	t.Run("merge with empty source", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===MERGE: keep.md <= a.md, ===\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})

	t.Run("marker without suffix", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===MOVE: x.md => HOME-dev-lib\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})

	t.Run("move without arrow", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===MOVE: x.md HOME-dev-lib===\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})

	t.Run("move with empty target", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===MOVE: x.md => ===\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})

	t.Run("archive without reason", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===ARCHIVE: y.md===\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})

	t.Run("archive superseded without ref", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===ARCHIVE: y.md superseded===\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})

	t.Run("archive expired with ref", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===ARCHIVE: y.md expired z.md===\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})

	t.Run("archive unknown reason", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===ARCHIVE: y.md whatever===\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})

	t.Run("archive unused rejected", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===ARCHIVE: y.md unused===\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})

	t.Run("archive duplicate rejected", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===ARCHIVE: y.md duplicate z.md===\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})
}

func TestParseRewrite(t *testing.T) {
	t.Run("rewrite block", func(t *testing.T) {
		plan, err := Parse(strings.NewReader("===REWRITE: x.md===\nline one\nline two\n===END===\n"))
		require.NoError(t, err)
		assert.Equal(t, []Change{{Kind: KindRewrite, File: "x.md", Content: []byte("line one\nline two\n")}}, plan.Changes)
	})

	t.Run("marker without suffix", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===REWRITE: x.md\nbody\n===END===\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})

	t.Run("empty file name", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===REWRITE: ===\nbody\n===END===\n"))
		require.ErrorIs(t, err, ErrMalformedMarker)
	})

	t.Run("unterminated block", func(t *testing.T) {
		_, err := Parse(strings.NewReader("===REWRITE: x.md===\nbody\n"))
		require.ErrorIs(t, err, ErrUnterminatedBlock)
	})
}

func TestFormat(t *testing.T) {
	t.Run("round trips every kind", func(t *testing.T) {
		changes := []Change{
			{Kind: KindMerge, File: "keep.md", From: []string{"a.md", "b.md"}, Content: []byte("---\nname: keep\n---\nbody\n")},
			{Kind: KindRewrite, File: "r.md", Content: []byte("---\nname: r\n---\nbody\n")},
			{Kind: KindMergeInto, File: "m.md", Target: "HOME-dev-lib", Content: []byte("---\nname: m\n---\nbody\n")},
			{Kind: KindMove, File: "x.md", Target: "HOME-dev-lib"},
			{Kind: KindArchive, File: "y.md", Reason: archive.ReasonSuperseded, Ref: "z.md"},
			{Kind: KindArchive, File: "y2.md", Reason: archive.ReasonExpired},
			{Kind: KindArchive, File: "y3.md", Reason: archive.ReasonLifted, Ref: layout.Rule("some-rule.md")},
		}

		plan, err := Parse(strings.NewReader(Format(changes)))
		require.NoError(t, err)
		assert.Equal(t, changes, plan.Changes)
	})

	t.Run("renders unused archive", func(t *testing.T) {
		out := Format([]Change{{Kind: KindArchive, File: "y.md", Reason: archive.ReasonUnused}})
		assert.Equal(t, "===ARCHIVE: y.md unused===\n", out)
	})
}
