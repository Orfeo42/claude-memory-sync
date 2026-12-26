package synclist

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"claude-memory-sync/internal/domain"
)

const FileName = "sync.yaml"

type Rules struct {
	Include []string `json:"include" yaml:"include"`
	Exclude []string `json:"exclude" yaml:"exclude"`
}

type Conflict string

const (
	ConflictLocal  Conflict = "local"
	ConflictRemote Conflict = "remote"
)

type Kind string

const (
	KindPlain  Kind = "plain"
	KindClaude Kind = "claude"
)

const DefaultRootName = "claude"

var rootNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

type Root struct {
	Path     string `json:"path"     yaml:"path"`
	Kind     Kind   `json:"kind"     yaml:"kind"`
	Send     Rules  `json:"send"     yaml:"send"`
	Receive  Rules  `json:"receive"  yaml:"receive"`
	Sessions Rules  `json:"sessions" yaml:"sessions,omitempty"`
}

type Client struct {
	Conflict Conflict        `json:"conflict" yaml:"conflict"`
	Roots    map[string]Root `json:"roots"    yaml:"roots"`
}

type Location struct {
	Root string
	Path string
}

type rawRules struct {
	Include *[]string `yaml:"include"`
	Exclude *[]string `yaml:"exclude"`
}

type rawRoot struct {
	Path     *string  `yaml:"path"`
	Kind     *string  `yaml:"kind"`
	Send     rawRules `yaml:"send"`
	Receive  rawRules `yaml:"receive"`
	Sessions rawRules `yaml:"sessions"`
}

type rawClient struct {
	Conflict *string             `yaml:"conflict"`
	Roots    *map[string]rawRoot `yaml:"roots"`
	Extracts yaml.Node           `yaml:"extracts"`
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
	return Client{
		Conflict: ConflictLocal,
		Roots: map[string]Root{
			DefaultRootName: {
				Path:    "~/.claude",
				Kind:    KindClaude,
				Send:    defaultRules(""),
				Receive: defaultRules(""),
			},
		},
	}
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

func (c Client) RootNames() []string {
	names := make([]string, 0, len(c.Roots))
	for name := range c.Roots {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func (r Root) validateSessions() error {
	if err := r.Sessions.Validate(); err != nil {
		return err
	}
	for _, pattern := range slices.Concat(r.Sessions.Include, r.Sessions.Exclude) {
		if strings.Contains(pattern, "/") {
			return domain.Error(domain.ErrValidation, "invalid session project pattern", slog.String("pattern", pattern))
		}
	}
	if r.Kind == KindPlain && len(r.Sessions.Include) > 0 {
		return domain.Error(domain.ErrValidation, "sessions need a root of a tool")
	}
	return nil
}

func parseRoot(name string, raw rawRoot) (Root, error) {
	if !rootNamePattern.MatchString(name) {
		return Root{}, domain.Error(domain.ErrValidation, "invalid sync root name", slog.String("root", name))
	}
	if raw.Path == nil || strings.TrimSpace(*raw.Path) == "" {
		return Root{}, domain.Error(domain.ErrValidation, "sync root path is required", slog.String("root", name))
	}
	root := Root{
		Path:     *raw.Path,
		Kind:     KindPlain,
		Send:     resolveRules(raw.Send, Rules{Include: []string{}, Exclude: []string{}}),
		Receive:  resolveRules(raw.Receive, Rules{Include: []string{}, Exclude: []string{}}),
		Sessions: resolveRules(raw.Sessions, Rules{}),
	}
	if raw.Kind != nil {
		root.Kind = Kind(*raw.Kind)
	}
	if root.Kind != KindPlain && root.Kind != KindClaude {
		return Root{}, domain.Error(domain.ErrValidation, "invalid sync root kind", slog.String("root", name), slog.String("kind", string(root.Kind)))
	}
	if err := root.Send.Validate(); err != nil {
		return Root{}, domain.WrapError(err, slog.String("root", name), slog.String("section", "send"))
	}
	if err := root.Receive.Validate(); err != nil {
		return Root{}, domain.WrapError(err, slog.String("root", name), slog.String("section", "receive"))
	}
	if err := root.validateSessions(); err != nil {
		return Root{}, domain.WrapError(err, slog.String("root", name), slog.String("section", "sessions"))
	}
	return root, nil
}

func ParseClient(data []byte) (Client, error) {
	var raw rawClient
	if err := decode(data, &raw); err != nil {
		return Client{}, err
	}
	if !raw.Extracts.IsZero() {
		return Client{}, domain.Error(domain.ErrValidation, "the top-level key extracts moved to sessions under the root of the tool")
	}
	client := DefaultClient()
	if raw.Conflict != nil {
		client.Conflict = Conflict(*raw.Conflict)
	}
	if client.Conflict != ConflictLocal && client.Conflict != ConflictRemote {
		return Client{}, domain.Error(domain.ErrValidation, "invalid sync conflict", slog.String("conflict", string(client.Conflict)))
	}
	if raw.Roots == nil {
		return client, nil
	}
	roots, err := parseRoots(*raw.Roots)
	if err != nil {
		return Client{}, err
	}
	client.Roots = roots
	return client, nil
}

func parseRoots(raw map[string]rawRoot) (map[string]Root, error) {
	roots := make(map[string]Root, len(raw))
	claudeRoot := ""
	for _, name := range slices.Sorted(maps.Keys(raw)) {
		root, err := parseRoot(name, raw[name])
		if err != nil {
			return nil, err
		}
		if root.Kind == KindClaude {
			if claudeRoot != "" {
				return nil, domain.Error(domain.ErrValidation, "more than one claude sync root", slog.String("root", name), slog.String("other_root", claudeRoot))
			}
			claudeRoot = name
		}
		roots[name] = root
	}
	return roots, nil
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

func (c Client) WithoutSessions() Client {
	roots := make(map[string]Root, len(c.Roots))
	for name, root := range c.Roots {
		root.Sessions = Rules{}
		roots[name] = root
	}
	c.Roots = roots
	return c
}

func (c Client) Marshal() ([]byte, error) {
	roots := make(map[string]Root, len(c.Roots))
	for name, root := range c.Roots {
		root.Send = explicit(root.Send)
		root.Receive = explicit(root.Receive)
		roots[name] = root
	}
	c.Roots = roots
	data, err := yaml.Marshal(c)
	if err != nil {
		return nil, domain.Error(domain.ErrInternal, "marshal sync list failed", slog.String("cause", err.Error()))
	}
	return data, nil
}

func Namespace(rootName string, kind Kind, localPath string) string {
	if kind == KindClaude {
		if strings.HasPrefix(localPath, "projects/") {
			return localPath
		}
		return "global/" + localPath
	}
	return "roots/" + rootName + "/" + localPath
}

func (c Client) claudeRoot() (string, bool) {
	for _, name := range c.RootNames() {
		if c.Roots[name].Kind == KindClaude {
			return name, true
		}
	}
	return "", false
}

func (c Client) Locate(nsPath string) (Location, bool) {
	if rest, ok := strings.CutPrefix(nsPath, "global/"); ok && rest != "" {
		name, found := c.claudeRoot()
		return Location{Root: name, Path: rest}, found
	}
	if rest, ok := strings.CutPrefix(nsPath, "projects/"); ok && rest != "" {
		name, found := c.claudeRoot()
		return Location{Root: name, Path: nsPath}, found
	}
	rest, ok := strings.CutPrefix(nsPath, "roots/")
	if !ok {
		return Location{}, false
	}
	name, localPath, ok := strings.Cut(rest, "/")
	if !ok || localPath == "" {
		return Location{}, false
	}
	root, exists := c.Roots[name]
	if !exists || root.Kind != KindPlain {
		return Location{}, false
	}
	return Location{Root: name, Path: localPath}, true
}

func (c Client) Sends(nsPath string) bool {
	location, ok := c.Locate(nsPath)
	if !ok {
		return false
	}
	return c.Roots[location.Root].Send.Match(location.Path)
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
