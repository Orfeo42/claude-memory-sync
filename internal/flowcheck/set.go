package flowcheck

import (
	"bytes"
	"embed"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/sessionextract"
)

const (
	SetMain     = "main"
	SetHeldBack = "held-back"

	noteRefSeparator = "/"
)

//go:embed sets/*.yaml
var setFiles embed.FS

type Set struct {
	Name     string    `yaml:"-"`
	Notes    []Note    `yaml:"notes"`
	Rules    []Rule    `yaml:"rules"`
	Skills   []Skill   `yaml:"skills"`
	Sessions []Session `yaml:"sessions"`
	Cases    []Case    `yaml:"cases"`
}

type Note struct {
	Project string `yaml:"project"`
	File    string `yaml:"file"`
	Content string `yaml:"content"`
}

type Rule struct {
	File    string `yaml:"file"`
	Content string `yaml:"content"`
}

type Skill struct {
	Name    string `yaml:"name"`
	Content string `yaml:"content"`
}

type Session struct {
	Project string  `yaml:"project"`
	Entries []Entry `yaml:"entries"`
}

type Entry struct {
	At   time.Time           `yaml:"at"`
	Kind sessionextract.Kind `yaml:"kind"`
	Text string              `yaml:"text"`
}

type Case struct {
	Name        string   `yaml:"name"`
	Category    string   `yaml:"category"`
	Kept        []string `yaml:"kept"`
	Once        []string `yaml:"once"`
	AtMostOnce  []string `yaml:"at_most_once"`
	Gone        []string `yaml:"gone"`
	OnlyInNotes []string `yaml:"only_in_notes"`
	Unchanged   []string `yaml:"unchanged"`
	Replaced    []string `yaml:"replaced"`
}

type seededFile struct {
	path    string
	content string
}

func Load(name string) (Set, error) {
	if name != SetMain && name != SetHeldBack {
		return Set{}, domain.Error(domain.ErrValidation, "unknown set", slog.String("set", name))
	}
	data, err := setFiles.ReadFile("sets/" + name + ".yaml")
	if err != nil {
		return Set{}, domain.Error(err, "read set failed", slog.String("set", name))
	}
	set, err := Parse(data)
	if err != nil {
		return Set{}, domain.WrapError(err, slog.String("set", name))
	}
	set.Name = name
	return set, nil
}

func Parse(data []byte) (Set, error) {
	var set Set
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&set); err != nil {
		return Set{}, domain.Error(domain.ErrValidation, "decode set failed", slog.String("cause", err.Error()))
	}
	if err := set.validate(); err != nil {
		return Set{}, err
	}
	return set, nil
}

func (s Set) seeded() []seededFile {
	files := make([]seededFile, 0, len(s.Notes)+len(s.Rules)+len(s.Skills))
	for _, note := range s.Notes {
		files = append(files, seededFile{path: layout.Note(note.Project, note.File), content: note.Content})
	}
	for _, rule := range s.Rules {
		files = append(files, seededFile{path: layout.Rule(rule.File), content: rule.Content})
	}
	for _, skill := range s.Skills {
		files = append(files, seededFile{path: layout.Skill(skill.Name), content: skill.Content})
	}
	return files
}

func (s Set) validate() error {
	paths := map[string]bool{}
	var texts []string
	for _, file := range s.seeded() {
		if !isLive(file.path) {
			return domain.Error(domain.ErrValidation, "seeded file is not a note, rule or skill", slog.String("path", file.path))
		}
		if paths[file.path] {
			return domain.Error(domain.ErrValidation, "two seeded files on one path", slog.String("path", file.path))
		}
		paths[file.path] = true
		texts = append(texts, normalize(file.content))
	}
	for _, session := range s.Sessions {
		if err := session.validate(); err != nil {
			return err
		}
		for _, entry := range session.Entries {
			texts = append(texts, normalize(entry.Text))
		}
	}

	return s.validateCases(paths, texts)
}

func (s Set) validateCases(paths map[string]bool, texts []string) error {
	if len(s.Cases) == 0 {
		return domain.Error(domain.ErrValidation, "set without cases")
	}
	names := map[string]bool{}
	for i, c := range s.Cases {
		if c.Name == "" {
			return domain.Error(domain.ErrValidation, "case without a name", slog.Int("position", i+1))
		}
		if names[c.Name] {
			return domain.Error(domain.ErrValidation, "case name used twice", slog.String("case", c.Name))
		}
		names[c.Name] = true
		if err := c.validate(paths, texts); err != nil {
			return domain.WrapError(err, slog.String("case", c.Name))
		}
	}
	return nil
}

func (s Session) validate() error {
	kinds := []sessionextract.Kind{
		sessionextract.KindUser, sessionextract.KindAssistant,
		sessionextract.KindToolCall, sessionextract.KindToolOutput,
	}
	for i, entry := range s.Entries {
		if !slices.Contains(kinds, entry.Kind) {
			return domain.Error(domain.ErrValidation, "unknown session entry kind",
				slog.String("project", s.Project), slog.String("kind", string(entry.Kind)))
		}
		if i > 0 && entry.At.Before(s.Entries[i-1].At) {
			return domain.Error(domain.ErrValidation, "session entries are not in time order", slog.String("project", s.Project))
		}
	}
	return nil
}

func (c Case) validate(paths map[string]bool, texts []string) error {
	if c.Category == "" {
		return domain.Error(domain.ErrValidation, "case without a category")
	}
	if len(c.Kept)+len(c.Once)+len(c.AtMostOnce)+len(c.Gone)+len(c.OnlyInNotes)+len(c.Unchanged)+len(c.Replaced) == 0 {
		return domain.Error(domain.ErrValidation, "case without an expectation")
	}
	for _, ref := range slices.Concat(c.Unchanged, c.Replaced) {
		project, file, _ := strings.Cut(ref, noteRefSeparator)
		if !paths[layout.Note(project, file)] {
			return domain.Error(domain.ErrValidation, "case names no seeded note", slog.String("note", ref))
		}
	}
	for _, phrase := range slices.Concat(c.Kept, c.Once, c.AtMostOnce, c.Gone, c.OnlyInNotes) {
		wanted := normalize(phrase)
		known := slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(text, wanted) })
		if wanted == "" || !known {
			return domain.Error(domain.ErrValidation, "phrase is in no seeded text", slog.String("phrase", phrase))
		}
	}
	return nil
}

func isLive(path string) bool {
	switch layout.Classify(path).Kind {
	case layout.KindNote, layout.KindRule, layout.KindSkill, layout.KindSkillFile, layout.KindAgent, layout.KindInstructions:
		return true
	default:
		return false
	}
}

func normalize(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}
