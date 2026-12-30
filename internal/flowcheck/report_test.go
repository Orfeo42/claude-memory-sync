package flowcheck

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/runs"
)

func TestReportText(t *testing.T) {
	set := Set{Name: "made-up", Cases: []Case{
		{Name: "first", Category: "duplicates"},
		{Name: "second", Category: "control"},
		{Name: "third", Category: "duplicates"},
	}}

	t.Run("mix of measured and not measured repetitions", func(t *testing.T) {
		report := newReport(set, []Repetition{
			{
				Number:      1,
				Flows:       []FlowRun{{Flow: flows.Lessons, Calls: 1, Status: runs.StatusSucceeded}, {Flow: flows.Dream, Calls: 4, Status: runs.StatusPartial}},
				Proposals:   []Proposal{{Reason: "merge\ntwo skills", Targets: []string{"a", "b"}}},
				FailedSteps: []FailedStep{{Flow: flows.Dream, Step: "dream:p", Error: "parse dream plan failed"}},
				failures:    map[string][]string{"first": {`lost: "x"`}},
			},
			{
				Number:      2,
				NotMeasured: "lessons made no model call",
				Flows:       []FlowRun{{Flow: flows.Lessons, Calls: 0, Status: runs.StatusSucceeded}},
			},
			{
				Number:   3,
				Flows:    []FlowRun{{Flow: flows.Lessons, Calls: 1, Status: runs.StatusSucceeded}},
				failures: map[string][]string{"first": {`lost: "x"`}, "third": {"removed: p/a.md"}},
			},
		})

		assert.Equal(t, `duplicates  first  0/2
    2x lost: "x"
duplicates  third  1/2
    1x removed: p/a.md
control  second  2/2

categories
  duplicates  1/4
  control  2/2

model calls
  run 1: lessons 1 (succeeded), dream 4 (partial)
  run 2: lessons 0 (succeeded), not measured: lessons made no model call
  run 3: lessons 1 (succeeded)

proposals
  run 1: merge two skills [a, b]

failed steps
  run 1: dream dream:p: parse dream plan failed
`, report.Text())
	})

	t.Run("nothing measured", func(t *testing.T) {
		report := newReport(set, []Repetition{{Number: 1, NotMeasured: "dream made no model call"}})

		assert.Equal(t, `duplicates  first  not measured
duplicates  third  not measured
control  second  not measured

categories
  duplicates  not measured
  control  not measured

model calls
  run 1: not measured: dream made no model call

proposals
  none

failed steps
  none
`, report.Text())
	})
}
