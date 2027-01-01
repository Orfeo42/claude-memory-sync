package corrections

import (
	"strings"
	"time"
	"unicode/utf8"

	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/habits"
)

const (
	maxBatchChars   = 150_000
	maxBatchMoments = 100
)

func Batches(planned Planned) []Batch {
	batches, lastBatch := packMoments(planned.Moments)
	if len(batches) == 0 {
		if len(planned.Days) == 0 && len(planned.Read) == 0 {
			return nil
		}
		batches = append(batches, Batch{Read: map[string]time.Time{}})
	}

	for _, day := range planned.Days {
		index := lastBatch[sessionID(day.Machine, day.Project, day.Session)]
		batches[index].Days = append(batches[index].Days, day)
	}
	for key, at := range planned.Read {
		index := lastBatch[key[:strings.LastIndex(key, "/")]]
		batches[index].Read[key] = at
	}
	for i := 1; i < len(batches); i++ {
		before := batches[i-1].Moments[len(batches[i-1].Moments)-1]
		after := batches[i].Moments[0]
		session := sessionID(before.Machine, before.Project, before.Session)
		if session == sessionID(after.Machine, after.Project, after.Session) && !before.At.Equal(after.At) {
			batches[i-1].Read[session+"/"+extractstore.MainLog] = before.At
		}
	}
	return batches
}

func packMoments(moments []habits.Moment) ([]Batch, map[string]int) {
	var batches []Batch
	lastBatch := map[string]int{}
	chars, count := 0, 0
	for _, moment := range moments {
		size := utf8.RuneCountInString(markBlock(count+1, moment))
		if len(batches) == 0 || chars+size > maxBatchChars || count == maxBatchMoments {
			batches = append(batches, Batch{Read: map[string]time.Time{}})
			chars, count = 0, 0
		}
		last := len(batches) - 1
		batches[last].Moments = append(batches[last].Moments, moment)
		chars += size
		count++
		lastBatch[sessionID(moment.Machine, moment.Project, moment.Session)] = last
	}
	return batches, lastBatch
}
