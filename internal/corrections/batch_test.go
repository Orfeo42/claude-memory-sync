package corrections_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/corrections"
	"claude-memory-sync/internal/habits"
)

const batchHalfText = 80_000

func moment(session string, minute int, text string) habits.Moment {
	return habits.Moment{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: session, At: at(minute), User: text}
}

func day(session string) habits.SessionDay {
	return habits.SessionDay{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: session, Day: "2026-03-01"}
}

func TestBatches(t *testing.T) {
	long := strings.Repeat("a", batchHalfText)

	t.Run("small moments share one batch", func(t *testing.T) {
		planned := corrections.Planned{
			Moments: []habits.Moment{moment("one", 1, "a"), moment("two", 2, "b")},
			Days:    []habits.SessionDay{day("one"), day("two")},
			Read:    map[string]time.Time{oneID + "/main": at(1), twoID + "/main": at(2)},
		}

		got := corrections.Batches(planned)

		assert.Equal(t, []corrections.Batch{{Moments: planned.Moments, Days: planned.Days, Read: planned.Read}}, got)
	})

	t.Run("a session split over two batches is finished by the later one", func(t *testing.T) {
		planned := corrections.Planned{
			Moments: []habits.Moment{moment("one", 1, long), moment("one", 2, long)},
			Days:    []habits.SessionDay{day("one")},
			Read:    map[string]time.Time{oneID + "/main": at(3), oneID + "/agent-a": at(4)},
		}

		got := corrections.Batches(planned)

		require.Len(t, got, 2)
		assert.Empty(t, got[0].Days)
		assert.Equal(t, map[string]time.Time{oneID + "/main": at(1)}, got[0].Read)
		assert.Equal(t, planned.Days, got[1].Days)
		assert.Equal(t, planned.Read, got[1].Read)
	})

	t.Run("the same time on both sides of a border moves nothing", func(t *testing.T) {
		planned := corrections.Planned{
			Moments: []habits.Moment{moment("one", 1, long), moment("one", 1, long)},
			Read:    map[string]time.Time{oneID + "/main": at(1)},
		}

		got := corrections.Batches(planned)

		require.Len(t, got, 2)
		assert.Empty(t, got[0].Read)
		assert.Equal(t, planned.Read, got[1].Read)
	})

	t.Run("an oversized moment has a batch of its own", func(t *testing.T) {
		planned := corrections.Planned{
			Moments: []habits.Moment{moment("one", 1, "a"), moment("one", 2, long+long), moment("one", 3, "b")},
		}

		got := corrections.Batches(planned)

		require.Len(t, got, 3)
		assert.Equal(t, []habits.Moment{planned.Moments[1]}, got[1].Moments)
	})

	t.Run("a batch holds at most 100 moments", func(t *testing.T) {
		moments := make([]habits.Moment, 101)
		for i := range moments {
			moments[i] = moment("one", i, "a")
		}

		got := corrections.Batches(corrections.Planned{Moments: moments})

		require.Len(t, got, 2)
		assert.Len(t, got[0].Moments, 100)
		assert.Len(t, got[1].Moments, 1)
	})

	t.Run("sessions without moments go to the first batch", func(t *testing.T) {
		planned := corrections.Planned{
			Moments: []habits.Moment{moment("one", 1, long), moment("one", 2, long)},
			Days:    []habits.SessionDay{day("two"), day("one")},
			Read:    map[string]time.Time{oneID + "/main": at(2), twoID + "/main": at(5)},
		}

		got := corrections.Batches(planned)

		require.Len(t, got, 2)
		assert.Equal(t, []habits.SessionDay{day("two")}, got[0].Days)
		assert.Equal(t, map[string]time.Time{oneID + "/main": at(1), twoID + "/main": at(5)}, got[0].Read)
	})

	t.Run("without moments one batch holds days and read times", func(t *testing.T) {
		planned := corrections.Planned{Days: []habits.SessionDay{day("one")}, Read: map[string]time.Time{oneID + "/main": at(1)}}

		got := corrections.Batches(planned)

		assert.Equal(t, []corrections.Batch{{Days: planned.Days, Read: planned.Read}}, got)
	})

	t.Run("nothing new gives no batch", func(t *testing.T) {
		assert.Empty(t, corrections.Batches(corrections.Planned{Read: map[string]time.Time{}}))
	})
}
