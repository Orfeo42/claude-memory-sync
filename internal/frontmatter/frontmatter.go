package frontmatter

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"claude-memory-sync/internal/domain"
)

type frontmatterError string

func (e frontmatterError) Error() string {
	return string(e)
}

const (
	ErrMalformed     frontmatterError = "malformed frontmatter"
	ErrAbsent        frontmatterError = "frontmatter is absent"
	ErrNoName        frontmatterError = "frontmatter has no name"
	ErrNoDescription frontmatterError = "frontmatter has no description"
	ErrNoType        frontmatterError = "frontmatter has no type"
	ErrToolShaped    frontmatterError = "frontmatter is tool-shaped"
)

type Document struct {
	Present     bool
	Name        string
	Description string
	Type        string
	AppliesTo   []string
	Updated     time.Time
	Body        string
}

type rawDocument struct {
	Name        string         `yaml:"name"`
	Description string         `yaml:"description"`
	Type        string         `yaml:"type"`
	Metadata    yaml.Node      `yaml:"metadata"`
	Paths       yaml.Node      `yaml:"paths"`
	AppliesTo   yaml.Node      `yaml:"applies_to"`
	Updated     plainTimestamp `yaml:"updated"`
}

type plainTimestamp struct {
	at time.Time
}

func (t *plainTimestamp) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.ScalarNode || node.Style != 0 {
		return nil
	}
	if at, err := time.Parse(time.RFC3339, node.Value); err == nil {
		t.at = at.UTC()
	}
	return nil
}

func Parse(content []byte) (Document, error) {
	lines, closing := splitBlock(content)
	if closing == 0 {
		return Document{Body: string(content)}, nil
	}

	block := bytes.Join(lines[1:closing], nil)
	doc := Document{Present: true, Body: string(bytes.Join(lines[closing+1:], nil))}

	var raw rawDocument
	if err := yaml.Unmarshal(block, &raw); err != nil {
		return doc, domain.Error(ErrMalformed, "parse frontmatter failed", slog.String("cause", err.Error()))
	}

	doc.Name = raw.Name
	doc.Description = raw.Description
	doc.Type = raw.Type
	if _, editable := topLevelItems(lines[1:closing]); editable {
		doc.Updated = raw.Updated.at
	}

	if raw.Metadata.Kind != 0 || raw.Paths.Kind != 0 {
		return doc, domain.Error(ErrToolShaped, "frontmatter uses metadata or paths")
	}

	globs := raw.AppliesTo

	if globs.Kind == yaml.ScalarNode {
		doc.AppliesTo = []string{globs.Value}
		return doc, nil
	}
	if globs.Kind != yaml.SequenceNode {
		return doc, nil
	}
	if err := globs.Decode(&doc.AppliesTo); err != nil {
		return doc, domain.Error(ErrMalformed, "parse frontmatter paths failed", slog.String("cause", err.Error()))
	}

	return doc, nil
}

func splitBlock(content []byte) ([][]byte, int) {
	lines := bytes.SplitAfter(content, []byte("\n"))
	if !isDelimiter(lines[0]) {
		return lines, 0
	}
	return lines, slices.IndexFunc(lines[1:], isDelimiter) + 1
}

func isDelimiter(line []byte) bool {
	return string(bytes.TrimRight(line, "\r\n")) == "---"
}

func (d Document) Summary() string {
	description := d.Description
	if description == "" {
		for line := range strings.Lines(d.Body) {
			if strings.HasPrefix(line, "#") {
				description = strings.TrimLeft(line, "#")
				break
			}
		}
	}
	return strings.Join(strings.Fields(description), " ")
}

func (d Document) Complete() error {
	switch {
	case !d.Present:
		return ErrAbsent
	case d.Name == "":
		return ErrNoName
	case d.Description == "":
		return ErrNoDescription
	case d.Type == "":
		return ErrNoType
	}
	return nil
}
