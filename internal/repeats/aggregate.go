package repeats

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/extractstore"
)

const idLength = 32

type index struct {
	details  map[string]*Detail
	sessions int
}

type tally struct {
	count     int
	firstAt   time.Time
	lastAt    time.Time
	places    []Place
	lastKey   extractstore.Key
	example   string
	exampleAt time.Time
	steps     []string
	orders    map[string]int
}

func (t *tally) add(key extractstore.Key, place Place) {
	if t.count == 0 || place.Time.Before(t.firstAt) {
		t.firstAt = place.Time
	}
	if t.count == 0 || place.Time.After(t.lastAt) {
		t.lastAt = place.Time
	}
	t.count++
	if len(t.places) == 0 || t.lastKey != key {
		t.places = append(t.places, place)
		t.lastKey = key
		return
	}
	if !place.Time.Before(t.places[len(t.places)-1].Time) {
		t.places[len(t.places)-1] = place
	}
}

func buildIndex(logs map[logKey]*findings) *index {
	keys := make([]logKey, 0, len(logs))
	sessions := map[extractstore.Key]struct{}{}
	for key := range logs {
		keys = append(keys, key)
		sessions[key.session] = struct{}{}
	}
	slices.SortFunc(keys, func(a, b logKey) int {
		return cmp.Or(
			strings.Compare(a.session.Machine, b.session.Machine),
			strings.Compare(a.session.Project, b.session.Project),
			strings.Compare(a.session.Session, b.session.Session),
			strings.Compare(a.log, b.log),
		)
	})

	built := &index{details: map[string]*Detail{}, sessions: len(sessions)}
	for pattern, found := range errorTallies(keys, logs) {
		built.put(KindError, pattern, found.example, found)
	}
	for pattern, found := range sequenceTallies(keys, logs, len(sessions)) {
		built.put(KindSequence, pattern, frequentOrder(found.orders), found)
	}
	return built
}

func (i *index) put(kind Kind, pattern, example string, found *tally) {
	sum := sha256.Sum256([]byte(string(kind) + "\x00" + pattern))
	id := hex.EncodeToString(sum[:])[:idLength]

	projects := make([]string, 0, len(found.places))
	machines := make([]string, 0, len(found.places))
	for _, place := range found.places {
		projects = append(projects, place.Project)
		machines = append(machines, place.Machine)
	}
	slices.Sort(projects)
	slices.Sort(machines)

	slices.SortStableFunc(found.places, func(a, b Place) int { return b.Time.Compare(a.Time) })

	i.details[id] = &Detail{
		Candidate: Candidate{
			ID:       id,
			Kind:     kind,
			Pattern:  pattern,
			Example:  example,
			Count:    found.count,
			Sessions: len(found.places),
			Projects: slices.Clone(slices.Compact(projects)),
			Machines: slices.Clone(slices.Compact(machines)),
			FirstAt:  found.firstAt,
			LastAt:   found.lastAt,
		},
		Places: slices.Clone(found.places[:min(len(found.places), maxPlaces)]),
	}
}
