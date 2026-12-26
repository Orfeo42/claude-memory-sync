package sessionextract

import (
	"cmp"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zricethezav/gitleaks/v8/detect"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/githook"
	"claude-memory-sync/internal/jsonl"
)

type Kind string

const (
	KindUser       Kind = "user"
	KindAssistant  Kind = "assistant"
	KindToolCall   Kind = "tool_call"
	KindToolOutput Kind = "tool_output"
)

const (
	minKnownSecretRunes = 8
	maxDecodeDepth      = 2
)

type Entry struct {
	Time time.Time `json:"time"`
	Kind Kind      `json:"kind"`
	Tool string    `json:"tool,omitempty"`
	Text string    `json:"text"`
	Cut  int       `json:"cut,omitempty"`

	Failed bool `json:"failed,omitempty"`
}

type Stats struct {
	Entries           int `json:"entries"`
	Redacted          int `json:"redacted"`
	DroppedSensitive  int `json:"dropped_sensitive"`
	DroppedSuspicious int `json:"dropped_suspicious"`
	SkippedOversize   int `json:"skipped_oversize"`
	SkippedUnreadable int `json:"skipped_unreadable"`
	SkippedHeadless   int `json:"skipped_headless"`
}

type Drop struct {
	Time   time.Time `json:"time"`
	Kind   Kind      `json:"kind"`
	Tool   string    `json:"tool,omitempty"`
	Reason string    `json:"reason"`
	Call   string    `json:"call,omitempty"`
}

type Extract struct {
	Entries []Entry `json:"entries"`
	Dropped []Drop  `json:"dropped"`
	Stats   Stats   `json:"stats"`
}

type Extractor struct {
	known    *strings.Replacer
	accepted int
	detector *detect.Detector
}

func New(knownSecrets []string) (*Extractor, error) {
	detector, err := detect.NewDetectorDefaultConfig()
	if err != nil {
		return nil, domain.Error(domain.ErrInternal, "load secret detection rules failed", slog.String("cause", err.Error()))
	}
	detector.MaxDecodeDepth = maxDecodeDepth
	detector.IgnoreGitleaksAllow = true

	known := make([]string, 0, len(knownSecrets))
	for _, secret := range knownSecrets {
		trimmed := strings.TrimSpace(secret)
		if utf8.RuneCountInString(trimmed) >= minKnownSecretRunes {
			known = append(known, trimmed)
		}
	}
	slices.SortFunc(known, func(a, b string) int { return cmp.Compare(len(b), len(a)) })

	pairs := make([]string, 0, replacerPairSize*len(known))
	for _, secret := range known {
		pairs = append(pairs, secret, githook.RedactedMarker)
	}

	return &Extractor{known: strings.NewReplacer(pairs...), accepted: len(known), detector: detector}, nil
}

func (e *Extractor) KnownSecrets() int {
	return e.accepted
}

func (e *Extractor) Read(_ Reader, r io.Reader) (Extract, error) {
	s := &session{
		extractor: e,
		result:    Extract{Entries: []Entry{}, Dropped: []Drop{}},
		seen:      map[string]bool{},
		calls:     map[string]toolCall{},
	}
	reader := jsonl.NewReader(r)
	for {
		err := reader.Next()
		if errors.Is(err, io.EOF) {
			s.result.Stats.Entries = len(s.result.Entries)
			return s.result, nil
		}
		if err != nil {
			return Extract{}, domain.Error(domain.ErrInternal, "read session log failed", slog.String("cause", err.Error()))
		}
		if reader.Oversize() {
			s.result.Stats.SkippedOversize++
			continue
		}
		s.handleLine(reader.Line())
	}
}
