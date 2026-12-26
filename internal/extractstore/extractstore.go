package extractstore

import (
	"context"
	"io"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/sessionextract"
)

const MainLog = "main"

type Key struct {
	Machine string
	Project string
	Session string
}

type LogSummary struct {
	Log     string    `json:"log"`
	Title   string    `json:"title"`
	FirstAt time.Time `json:"first_at"`
	LastAt  time.Time `json:"last_at"`
	Entries int       `json:"entries"`
	Dropped int       `json:"dropped"`
	Bytes   int64     `json:"bytes"`
}

type Session struct {
	ID        string    `json:"id"`
	Machine   string    `json:"machine"`
	Project   string    `json:"project"`
	Session   string    `json:"session"`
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

type PutResult struct {
	Stored  bool
	Entries int
	Dropped int
}

type Cleaner interface {
	CleanEntry(entry sessionextract.Entry) (sessionextract.Entry, bool)
}

type Store struct {
	Dir string
}

func notImplemented() error {
	return domain.Error(domain.ErrInternal, "not implemented")
}

func (k Key) ID() string {
	return ""
}

func (k Key) Validate() error {
	return notImplemented()
}

func ValidLog(log string) bool {
	return log == MainLog
}

func (s Store) Put(ctx context.Context, key Key, log string, content io.Reader, cleaner Cleaner) (PutResult, error) {
	return PutResult{}, notImplemented()
}

func (s Store) List(ctx context.Context, query Query) (Listing, error) {
	return Listing{}, notImplemented()
}

func (s Store) Get(ctx context.Context, id string) (SessionDetail, error) {
	return SessionDetail{}, notImplemented()
}

func (s Store) Entries(ctx context.Context, id, log string, offset, limit int) (EntryPage, error) {
	return EntryPage{}, notImplemented()
}

func (s Store) Delete(ctx context.Context, id string) error {
	return notImplemented()
}

func (s Store) DeleteProject(ctx context.Context, project string) (int, error) {
	return 0, notImplemented()
}

func (s Store) Expire(ctx context.Context, before time.Time) (int, error) {
	return 0, notImplemented()
}
