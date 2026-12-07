package topics

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
)

const (
	Dir        = "topics"
	typeTopic  = "topic"
	maxSlugLen = 60
	parentLine = "Parent: [["
	entriesHdr = "## Entries"
)

var (
	slugPattern  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	plainPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 ,.()/_-]*$`)
)

type Topic struct {
	Slug        string
	Description string
	Parent      string
	Entries     []string
}

func Path(slug string) string {
	return path.Join(Dir, slug+".md")
}

func ValidSlug(slug string) bool {
	return len(slug) <= maxSlugLen && slugPattern.MatchString(slug)
}

func Parse(slug string, content []byte) (Topic, error) {
	if !ValidSlug(slug) {
		return Topic{}, domain.Error(domain.ErrValidation, "invalid topic slug", slog.String("slug", slug))
	}
	doc, err := frontmatter.Parse(content)
	if err != nil {
		return Topic{}, domain.WrapError(err, slog.String("slug", slug))
	}
	if !doc.Present || doc.Name != slug || doc.Type != typeTopic {
		return Topic{}, domain.Error(domain.ErrValidation, "topic frontmatter mismatch", slog.String("slug", slug))
	}

	topic := Topic{Slug: slug, Description: doc.Description}
	parseBody(&topic, doc.Body)
	topic.Entries = normalized(topic.Entries)
	return topic, nil
}

func parseBody(topic *Topic, body string) {
	inEntries := false
	for line := range strings.Lines(body) {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, parentLine) && strings.HasSuffix(line, "]]"):
			topic.Parent = strings.TrimSuffix(strings.TrimPrefix(line, parentLine), "]]")
		case line == entriesHdr:
			inEntries = true
		case strings.HasPrefix(line, "#"):
			inEntries = false
		case inEntries && strings.HasPrefix(line, "- "):
			topic.Entries = append(topic.Entries, strings.TrimSpace(strings.TrimPrefix(line, "- ")))
		}
	}
}

func (t Topic) Marshal() []byte {
	var out strings.Builder
	out.WriteString("---\nname: " + t.Slug + "\ndescription: " + yamlScalar(t.Description) + "\nmetadata:\n  type: topic\n---\n\n")
	if t.Parent != "" {
		out.WriteString(parentLine + t.Parent + "]]\n\n")
	}
	out.WriteString(entriesHdr + "\n\n")
	for _, entry := range normalized(t.Entries) {
		out.WriteString("- " + entry + "\n")
	}
	return []byte(out.String())
}

func yamlScalar(value string) string {
	if plainPattern.MatchString(value) && !strings.HasSuffix(value, " ") && !isYAMLKeyword(value) {
		return value
	}
	return strconv.Quote(value)
}

func isYAMLKeyword(value string) bool {
	switch strings.ToLower(value) {
	case "true", "false", "yes", "no", "null", "on", "off", "y", "n":
		return true
	}
	return false
}

func normalized(entries []string) []string {
	sorted := slices.Clone(entries)
	slices.Sort(sorted)
	return slices.Compact(sorted)
}

func Load(workDir string) (map[string]Topic, error) {
	root, err := os.OpenRoot(workDir)
	if err != nil {
		return nil, domain.Error(err, "open work tree failed")
	}
	defer root.Close()

	return loadRoot(root)
}

func loadRoot(root *os.Root) (map[string]Topic, error) {
	topics := map[string]Topic{}
	dirEntries, err := fs.ReadDir(root.FS(), Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return topics, nil
	}
	if err != nil {
		return nil, domain.Error(err, "read topics directory failed")
	}

	for _, dirEntry := range dirEntries {
		slug, ok := strings.CutSuffix(dirEntry.Name(), ".md")
		if !ok || !dirEntry.Type().IsRegular() {
			continue
		}
		filePath := path.Join(Dir, dirEntry.Name())
		content, err := root.ReadFile(filePath)
		if err != nil {
			return nil, domain.Error(err, "read topic file failed", slog.String("path", filePath))
		}
		topic, err := Parse(slug, content)
		if err != nil {
			return nil, domain.WrapError(err, slog.String("path", filePath))
		}
		topics[slug] = topic
	}
	return topics, nil
}
