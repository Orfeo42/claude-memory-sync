package sessionextract

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/githook"
)

const stamp = "2026-12-01T10:00:00.000Z"

func TestWriteEntries(t *testing.T) {
	t.Run("round trips through ReadEntries", func(t *testing.T) {
		at, err := time.Parse(time.RFC3339, stamp)
		require.NoError(t, err)
		want := []Entry{
			{Time: at, Kind: KindUser, Text: "hello\nalpha-pc"},
			{Time: at, Kind: KindToolCall, Tool: ToolShell, Text: "ls", Cut: 3, Call: 1},
			{Time: at, Kind: KindToolOutput, Tool: ToolShell, Text: "no such file", Failed: true, Call: 1},
		}
		var buffer bytes.Buffer

		require.NoError(t, WriteEntries(&buffer, want))
		got := []Entry{}
		for entry, err := range ReadEntries(&buffer) {
			require.NoError(t, err)
			got = append(got, entry)
		}

		assert.Equal(t, want, got)
	})
}

func TestReadEntries(t *testing.T) {
	t.Run("reports a broken line after the good ones", func(t *testing.T) {
		input := `{"kind":"user","text":"first"}` + "\n{not json\n"
		var texts []string
		var failure error

		for entry, err := range ReadEntries(strings.NewReader(input)) {
			if err != nil {
				failure = err
				continue
			}
			texts = append(texts, entry.Text)
		}

		assert.Equal(t, []string{"first"}, texts)
		require.ErrorIs(t, failure, domain.ErrValidation)
	})

	t.Run("stops when the caller stops", func(t *testing.T) {
		input := `{"kind":"user","text":"first"}` + "\n" + `{"kind":"user","text":"second"}` + "\n"
		var texts []string

		for entry, err := range ReadEntries(strings.NewReader(input)) {
			require.NoError(t, err)
			texts = append(texts, entry.Text)
			break
		}

		assert.Equal(t, []string{"first"}, texts)
	})
}

func TestCleanEntry(t *testing.T) {
	password := "Zq8vN3kL" + "p2Xr7Tb9"

	t.Run("keeps clean text unchanged", func(t *testing.T) {
		extractor, err := New(nil)
		require.NoError(t, err)
		entry := Entry{Kind: KindUser, Tool: ToolShell, Text: "list alpha-project", Cut: 2}

		got, ok := extractor.CleanEntry(entry)

		assert.True(t, ok)
		assert.Equal(t, entry, got)
	})

	t.Run("replaces a named password", func(t *testing.T) {
		extractor, err := New(nil)
		require.NoError(t, err)

		got, ok := extractor.CleanEntry(Entry{Kind: KindUser, Text: "password: " + password})

		assert.True(t, ok)
		assert.Equal(t, "password: "+githook.RedactedMarker, got.Text)
	})

	t.Run("leaves cleaned text the same when cleaned again", func(t *testing.T) {
		extractor, err := New(nil)
		require.NoError(t, err)
		first, ok := extractor.CleanEntry(Entry{Kind: KindUser, Text: "password: " + password})
		require.True(t, ok)

		second, ok := extractor.CleanEntry(first)

		assert.True(t, ok)
		assert.Equal(t, first, second)
	})

	t.Run("refuses an entry gitleaks still flags", func(t *testing.T) {
		extractor, err := New(nil)
		require.NoError(t, err)
		leftover := "hooks.slack.com/services/" + "OrchidLantern/MeadowHarbor/CopperWillowSummit"

		got, ok := extractor.CleanEntry(Entry{Kind: KindUser, Text: "use " + leftover + " now"})

		assert.False(t, ok)
		assert.Equal(t, Entry{}, got)
	})
}
