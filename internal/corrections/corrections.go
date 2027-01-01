package corrections

import (
	"time"

	"claude-memory-sync/internal/habits"
)

type Planned struct {
	Moments    []habits.Moment
	Days       []habits.SessionDay
	Read       map[string]time.Time
	Unreadable int
}

type Batch struct {
	Moments []habits.Moment
	Days    []habits.SessionDay
	Read    map[string]time.Time
}

type Sorted struct {
	HabitID       *string
	SecondHabitID *string
	Verdict       habits.Verdict
}
