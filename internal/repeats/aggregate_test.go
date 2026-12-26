package repeats

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"claude-memory-sync/internal/extractstore"
)

func TestBuildIndex(t *testing.T) {
	t.Run("takes the example from the newest occurrence", func(t *testing.T) {
		logs := map[logKey]*findings{
			{session: extractstore.Key{Session: "s1"}}: {errors: []occurrence{{pattern: "p", line: "new", at: testTime.Add(time.Hour)}}},
			{session: extractstore.Key{Session: "s2"}}: {errors: []occurrence{{pattern: "p", line: "old", at: testTime}}},
		}

		built := buildIndex(logs)

		assert.Equal(t, 2, built.sessions)
		assert.Len(t, built.details, 1)
		for _, detail := range built.details {
			assert.Equal(t, "new", detail.Example)
			assert.Equal(t, testTime, detail.FirstAt)
			assert.Equal(t, testTime.Add(time.Hour), detail.LastAt)
			assert.Equal(t, "new", detail.Places[0].Text)
		}
	})

	t.Run("gives the same pattern of two kinds two ids", func(t *testing.T) {
		index := &index{details: map[string]*Detail{}}

		index.put(KindError, "p", "p", &tally{})
		index.put(KindSequence, "p", "p", &tally{})

		assert.Len(t, index.details, 2)
	})
}
