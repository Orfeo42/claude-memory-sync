package syncwire_test

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/syncwire"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errFakeRead = errors.New("fake read failure")

type failingReaderAt struct{}

func (failingReaderAt) ReadAt([]byte, int64) (int, error) {
	return 0, errFakeRead
}

type failingWriter struct {
	remaining int
}

func (w *failingWriter) Write(p []byte) (int, error) {
	if w.remaining == 0 {
		return 0, errFakeRead
	}
	w.remaining--
	return len(p), nil
}

func alphaHeader(log string) syncwire.ExtractHeader {
	return syncwire.ExtractHeader{Tool: "claude", Project: "alpha-project", Session: "alpha-session", Log: log, Dropped: 1, From: 2, To: 3}
}

func partsOf(body string) ([]syncwire.ExtractPart, error) {
	return syncwire.ExtractParts(strings.NewReader(body), int64(len(body)))
}

func TestWriteExtract(t *testing.T) {
	t.Run("writes the header with the content size then the content", func(t *testing.T) {
		out := &bytes.Buffer{}
		header := alphaHeader("main")
		header.Size = 999

		require.NoError(t, syncwire.WriteExtract(out, header, []byte("abc")))

		line, content, found := strings.Cut(out.String(), "\n")
		require.True(t, found)
		assert.JSONEq(t, `{"tool":"claude","project":"alpha-project","session":"alpha-session","log":"main","dropped":1,"from":2,"to":3,"size":3}`, line)
		assert.Equal(t, "abc", content)
	})

	t.Run("reports a failed header write", func(t *testing.T) {
		err := syncwire.WriteExtract(&failingWriter{}, alphaHeader("main"), []byte("abc"))

		assert.ErrorIs(t, err, domain.ErrInternal)
	})

	t.Run("reports a failed content write", func(t *testing.T) {
		err := syncwire.WriteExtract(&failingWriter{remaining: 1}, alphaHeader("main"), []byte("abc"))

		assert.ErrorIs(t, err, domain.ErrInternal)
	})
}

func TestExtractParts(t *testing.T) {
	t.Run("reads back several parts including an empty one", func(t *testing.T) {
		out := &bytes.Buffer{}
		require.NoError(t, syncwire.WriteExtract(out, alphaHeader("main"), []byte("first\nline\n")))
		require.NoError(t, syncwire.WriteExtract(out, alphaHeader("agent-empty"), nil))
		require.NoError(t, syncwire.WriteExtract(out, alphaHeader("agent-last"), []byte{0, 1, '\n'}))
		body := bytes.NewReader(out.Bytes())

		parts, err := syncwire.ExtractParts(body, int64(out.Len()))

		require.NoError(t, err)
		require.Len(t, parts, 3)
		first, err := io.ReadAll(io.NewSectionReader(body, parts[0].Offset, parts[0].Header.Size))
		require.NoError(t, err)
		last, err := io.ReadAll(io.NewSectionReader(body, parts[2].Offset, parts[2].Header.Size))
		require.NoError(t, err)
		assert.Equal(t, "first\nline\n", string(first))
		assert.Equal(t, []byte{0, 1, '\n'}, last)
		assert.Zero(t, parts[1].Header.Size)
		want := alphaHeader("agent-empty")
		assert.Equal(t, want, parts[1].Header)
	})

	t.Run("gives no parts for an empty body", func(t *testing.T) {
		parts, err := partsOf("")

		require.NoError(t, err)
		assert.Empty(t, parts)
	})

	t.Run("rejects an incomplete header", func(t *testing.T) {
		_, err := partsOf(`{"size":0}`)

		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("rejects a header longer than the limit", func(t *testing.T) {
		_, err := partsOf(`{"project":"` + strings.Repeat("a", 8<<10) + `","size":0}` + "\n")

		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("rejects content shorter than its size", func(t *testing.T) {
		_, err := partsOf(`{"size":4}` + "\nabc")

		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("rejects a negative size", func(t *testing.T) {
		_, err := partsOf(`{"size":-1}` + "\n")

		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("rejects an unreadable header", func(t *testing.T) {
		_, err := partsOf("not json\n")

		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("reads as many parts as the limit", func(t *testing.T) {
		parts, err := partsOf(strings.Repeat(`{"size":0}`+"\n", syncwire.MaxExtractBatchParts))

		require.NoError(t, err)
		assert.Len(t, parts, syncwire.MaxExtractBatchParts)
	})

	t.Run("rejects more parts than the limit", func(t *testing.T) {
		parts, err := partsOf(strings.Repeat(`{"size":0}`+"\n", syncwire.MaxExtractBatchParts+1))

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, parts)
	})

	t.Run("reports a failed read", func(t *testing.T) {
		_, err := syncwire.ExtractParts(failingReaderAt{}, 10)

		assert.ErrorIs(t, err, domain.ErrInternal)
	})
}
