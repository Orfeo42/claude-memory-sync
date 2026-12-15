package synclist

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"claude-memory-sync/internal/domain"
)

const FileName = "sync.yaml"

type Rules struct {
	Include []string `yaml:"include"`
	Exclude []string `yaml:"exclude"`
}

type Conflict string

const (
	ConflictLocal  Conflict = "local"
	ConflictRemote Conflict = "remote"
)

type Client struct {
	Conflict Conflict `yaml:"conflict"`
	Send     Rules    `yaml:"send"`
	Receive  Rules    `yaml:"receive"`
}

type rawRules struct {
	Include *[]string `yaml:"include"`
	Exclude *[]string `yaml:"exclude"`
}

type rawClient struct {
	Conflict *string  `yaml:"conflict"`
	Send     rawRules `yaml:"send"`
	Receive  rawRules `yaml:"receive"`
}

func normalise(pattern string) string {
	pattern = strings.TrimSpace(pattern)
	pattern = strings.TrimPrefix(pattern, "./")
	return strings.TrimRight(pattern, "/")
}

func segments(value string) []string {
	if value == "" {
		return nil
	}
	return strings.Split(value, "/")
}

func segmentsMatch(patternSegments, pathSegments []string, count int) bool {
	for i := range count {
		ok, err := path.Match(patternSegments[i], pathSegments[i])
		if err != nil || !ok {
			return false
		}
	}
	return true
}

func patternMatches(pattern, value string) bool {
	patternSegments := segments(normalise(pattern))
	if len(patternSegments) == 0 {
		return false
	}
	pathSegments := segments(value)
	if len(patternSegments) > len(pathSegments) {
		return false
	}
	return segmentsMatch(patternSegments, pathSegments, len(patternSegments))
}

func (r Rules) Match(value string) bool {
	if !slices.ContainsFunc(r.Include, func(p string) bool { return patternMatches(p, value) }) {
		return false
	}
	return !slices.ContainsFunc(r.Exclude, func(p string) bool { return patternMatches(p, value) })
}

func (r Rules) MayContain(dir string) bool {
	if dir == "" || dir == "." {
		return len(r.Include) > 0
	}
	if slices.ContainsFunc(r.Exclude, func(p string) bool { return patternMatches(p, dir) }) {
		return false
	}
	dirSegments := segments(dir)
	return slices.ContainsFunc(r.Include, func(p string) bool {
		patternSegments := segments(normalise(p))
		count := min(len(patternSegments), len(dirSegments))
		if count == 0 {
			return false
		}
		return segmentsMatch(patternSegments, dirSegments, count)
	})
}

func (r Rules) Validate() error {
	for _, pattern := range slices.Concat(r.Include, r.Exclude) {
		if err := validatePattern(pattern); err != nil {
			return err
		}
	}
	return nil
}

func validatePattern(pattern string) error {
	normalised := normalise(pattern)
	if normalised == "" || strings.HasPrefix(normalised, "/") {
		return domain.Error(domain.ErrValidation, "invalid sync pattern", slog.String("pattern", pattern))
	}
	for _, segment := range strings.Split(normalised, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return domain.Error(domain.ErrValidation, "invalid sync pattern", slog.String("pattern", pattern))
		}
		if _, err := path.Match(segment, ""); errors.Is(err, path.ErrBadPattern) {
			return domain.Error(domain.ErrValidation, "invalid sync pattern", slog.String("pattern", pattern))
		}
	}
	return nil
}

func defaultRules(prefix string) Rules {
	return Rules{
		Include: []string{
			prefix + "CLAUDE.md",
			prefix + "rules/*.md",
			prefix + "skills",
			prefix + "agents",
			"projects/*/memory",
		},
		Exclude: []string{prefix + "skills/synced", prefix + "skills/.trash"},
	}
}

func DefaultClient() Client {
	return Client{Conflict: ConflictLocal, Send: defaultRules(""), Receive: defaultRules("")}
}

func DefaultServer() Rules {
	return defaultRules("global/")
}

func resolveRules(raw rawRules, defaults Rules) Rules {
	rules := defaults
	if raw.Include != nil {
		rules.Include = slices.Clone(*raw.Include)
		if rules.Include == nil {
			rules.Include = []string{}
		}
	}
	if raw.Exclude != nil {
		rules.Exclude = slices.Clone(*raw.Exclude)
		if rules.Exclude == nil {
			rules.Exclude = []string{}
		}
	}
	return rules
}

func decode(data []byte, out any) error {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(out); err != nil && !errors.Is(err, io.EOF) {
		return domain.Error(domain.ErrValidation, "parse sync list failed", slog.String("cause", err.Error()))
	}
	return nil
}

func ParseClient(data []byte) (Client, error) {
	var raw rawClient
	if err := decode(data, &raw); err != nil {
		return Client{}, err
	}
	defaults := DefaultClient()
	client := Client{
		Conflict: defaults.Conflict,
		Send:     resolveRules(raw.Send, defaults.Send),
		Receive:  resolveRules(raw.Receive, defaults.Receive),
	}
	if raw.Conflict != nil {
		client.Conflict = Conflict(*raw.Conflict)
	}
	if client.Conflict != ConflictLocal && client.Conflict != ConflictRemote {
		return Client{}, domain.Error(domain.ErrValidation, "invalid sync conflict", slog.String("conflict", string(client.Conflict)))
	}
	if err := client.Send.Validate(); err != nil {
		return Client{}, domain.WrapError(err, slog.String("section", "send"))
	}
	if err := client.Receive.Validate(); err != nil {
		return Client{}, domain.WrapError(err, slog.String("section", "receive"))
	}
	return client, nil
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func explicit(r Rules) Rules {
	return Rules{Include: nonNil(r.Include), Exclude: nonNil(r.Exclude)}
}

func (c Client) Marshal() ([]byte, error) {
	c.Send = explicit(c.Send)
	c.Receive = explicit(c.Receive)
	data, err := yaml.Marshal(c)
	if err != nil {
		return nil, domain.Error(domain.ErrInternal, "marshal sync list failed", slog.String("cause", err.Error()))
	}
	return data, nil
}

func ParseServer(data []byte) (Rules, error) {
	var raw rawRules
	if err := decode(data, &raw); err != nil {
		return Rules{}, err
	}
	rules := resolveRules(raw, DefaultServer())
	if err := rules.Validate(); err != nil {
		return Rules{}, err
	}
	return rules, nil
}

func MarshalServer(r Rules) ([]byte, error) {
	data, err := yaml.Marshal(explicit(r))
	if err != nil {
		return nil, domain.Error(domain.ErrInternal, "marshal sync list failed", slog.String("cause", err.Error()))
	}
	return data, nil
}

func ParseLines(text string) []string {
	patterns := []string{}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		patterns = append(patterns, line)
	}
	return patterns
}

func JoinLines(patterns []string) string {
	return strings.Join(patterns, "\n")
}
