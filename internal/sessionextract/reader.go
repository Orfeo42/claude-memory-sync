package sessionextract

import (
	"io"
	"time"
)

const ToolShell = "shell"

type SkipReason string

const (
	SkipOversize   SkipReason = "oversize"
	SkipUnreadable SkipReason = "unreadable"
	SkipHeadless   SkipReason = "headless"
)

type Event struct {
	Time    time.Time
	Kind    Kind
	Tool    string
	Text    string
	Failed  bool
	CallID  string
	Command string
	Paths   []string
	Offset  int64
}

type Sink interface {
	Event(event Event)
	Skip(reason SkipReason)
}

type Log struct {
	Rel     string
	Project string
	Session string
	Name    string
	Size    int64
	ModTime time.Time
}

type Reader interface {
	Tool() string
	Logs(root string) ([]Log, error)
	Read(source io.Reader, sink Sink) error
}
