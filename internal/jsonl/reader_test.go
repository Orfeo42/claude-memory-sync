package jsonl

import (
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNext(t *testing.T) {
	t.Run("returns each line with its consumed bytes", func(t *testing.T) {
		r := NewReader(strings.NewReader("one\nthree\n"))

		require.NoError(t, r.Next())
		assert.Equal(t, "one\n", string(r.Line()))
		assert.Equal(t, int64(4), r.Consumed())
		require.NoError(t, r.Next())
		assert.Equal(t, "three\n", string(r.Line()))
		assert.Equal(t, int64(6), r.Consumed())
		assert.ErrorIs(t, r.Next(), io.EOF)
	})

	t.Run("does not return an unterminated last line", func(t *testing.T) {
		r := NewReader(strings.NewReader("partial"))

		assert.ErrorIs(t, r.Next(), io.EOF)
	})

	t.Run("joins a line longer than the read buffer", func(t *testing.T) {
		long := strings.Repeat("x", readBufferBytes*2) + "\n"
		r := NewReader(strings.NewReader(long))

		require.NoError(t, r.Next())
		assert.Equal(t, long, string(r.Line()))
		assert.False(t, r.Oversize())
	})

	t.Run("flags an oversize line and continues with the next", func(t *testing.T) {
		huge := strings.Repeat("x", MaxLineBytes) + "\n"
		r := NewReader(strings.NewReader(huge + "next\n"))

		require.NoError(t, r.Next())
		assert.True(t, r.Oversize())
		assert.Empty(t, r.Line())
		assert.Equal(t, int64(len(huge)), r.Consumed())
		require.NoError(t, r.Next())
		assert.False(t, r.Oversize())
		assert.Equal(t, "next\n", string(r.Line()))
	})
}
