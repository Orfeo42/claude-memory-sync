package frontmatter

import (
	"errors"
	"time"
)

func Restated(old, updated []byte, at time.Time) []byte {
	next, err := Parse(updated)
	if errors.Is(err, ErrMalformed) || next.Updated.IsZero() {
		return SetUpdated(updated, at)
	}
	previous, err := Parse(old)
	if !errors.Is(err, ErrMalformed) && previous.Updated.Truncate(time.Millisecond).Equal(next.Updated.Truncate(time.Millisecond)) {
		return SetUpdated(updated, at)
	}
	return SetUpdated(updated, next.Updated)
}
