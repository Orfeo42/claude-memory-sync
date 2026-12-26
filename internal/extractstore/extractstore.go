package extractstore

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/machines"
	"claude-memory-sync/internal/sessionextract"
	"claude-memory-sync/internal/usage"
)

const MainLog = "main"

const (
	idSeparator     = "\x00"
	idLength        = 32
	maxNameBytes    = 255
	maxMachineBytes = maxNameBytes - len(lockSuffix)
	lockSuffix      = ".lock"
	markerSuffix    = ".deleted"
	logSuffix       = ".jsonl.gz"
	tempPattern     = ".put-*.tmp"
	dirPerm         = 0o700
	filePerm        = 0o600
)

var (
	sessionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)
	toolPattern    = regexp.MustCompile(`^([a-z][a-z0-9-]{0,31})?$`)
	logPattern     = regexp.MustCompile(`^(main|agent-[A-Za-z0-9_-]{1,64})$`)
)

type Key struct {
	Machine string
	Project string
	Session string
}

type LogSummary struct {
	Log     string    `json:"log"`
	Tool    string    `json:"tool"`
	Title   string    `json:"title"`
	FirstAt time.Time `json:"first_at"`
	LastAt  time.Time `json:"last_at"`
	Entries int       `json:"entries"`
	Dropped int       `json:"dropped"`
	Bytes   int64     `json:"bytes"`
	Source  int64     `json:"source"`
}

type Session struct {
	ID        string    `json:"id"`
	Machine   string    `json:"machine"`
	Project   string    `json:"project"`
	Session   string    `json:"session"`
	Tool      string    `json:"tool"`
	Title     string    `json:"title"`
	FirstAt   time.Time `json:"first_at"`
	LastAt    time.Time `json:"last_at"`
	Entries   int       `json:"entries"`
	Subagents int       `json:"subagents"`
	Bytes     int64     `json:"bytes"`
}

type SessionDetail struct {
	Session
	Logs []LogSummary `json:"logs"`
}

type ProjectTotal struct {
	Project  string `json:"project"`
	Sessions int    `json:"sessions"`
	Bytes    int64  `json:"bytes"`
}

type Query struct {
	Machine string
	Project string
	Offset  int
	Limit   int
}

type Listing struct {
	Sessions []Session      `json:"sessions"`
	Total    int            `json:"total"`
	Projects []ProjectTotal `json:"projects"`
	Machines []string       `json:"machines"`
}

type EntryPage struct {
	Entries []sessionextract.Entry `json:"entries"`
	Total   int                    `json:"total"`
}

type LogRef struct {
	Key     Key
	Log     string
	Size    int64
	ModTime time.Time
}

type Upload struct {
	Log     string
	Tool    string
	Dropped int
	From    int64
	To      int64
	Content io.Reader
}

func (u Upload) Validate() error {
	if !ValidLog(u.Log) {
		return domain.Error(domain.ErrValidation, "session log name is not allowed", slog.String("log", u.Log))
	}
	if !toolPattern.MatchString(u.Tool) {
		return domain.Error(domain.ErrValidation, "tool name is not allowed", slog.String("tool", u.Tool))
	}
	if u.Dropped < 0 {
		return domain.Error(domain.ErrValidation, "dropped count is negative", slog.Int("dropped", u.Dropped))
	}
	if u.From < 0 || u.To < 0 || u.To < u.From {
		return domain.Error(domain.ErrValidation, "session log range is not allowed", slog.Int64("from", u.From), slog.Int64("to", u.To))
	}
	return nil
}

type PutResult struct {
	Stored  bool
	Moved   bool
	Entries int
	Dropped int
}

type Cleaner interface {
	CleanEntry(entry sessionextract.Entry) (sessionextract.Entry, bool)
}

type Store struct {
	Dir string
}

func (k Key) ID() string {
	sum := sha256.Sum256([]byte(strings.Join([]string{k.Machine, k.Project, k.Session}, idSeparator)))
	return hex.EncodeToString(sum[:])[:idLength]
}

func (k Key) Validate() error {
	if !machines.ValidName(k.Machine) || len(k.Machine) > maxMachineBytes {
		return domain.Error(domain.ErrValidation, "machine name is not allowed", slog.String("machine", k.Machine))
	}
	if !validProject(k.Project) {
		return domain.Error(domain.ErrValidation, "project name is not allowed", slog.String("project", k.Project))
	}
	if !sessionPattern.MatchString(k.Session) {
		return domain.Error(domain.ErrValidation, "session id is not allowed", slog.String("session", k.Session))
	}
	return nil
}

func ValidLog(log string) bool {
	return logPattern.MatchString(log)
}

func validProject(project string) bool {
	return usage.ValidProject(project) && project != "." && project != ".." &&
		len(project) <= maxNameBytes && utf8.ValidString(project)
}
