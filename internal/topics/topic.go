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
	"claude-memory-sync/internal/layout"
)

const (
	Dir        = "topics"
	IndexFile  = "INDEX.md"
	typeTopic  = "topic"
	maxSlugLen = 60
	parentLine = "Parent: [["
	linkOpen   = "[["
	linkClose  = "]]"
	factSource = " (sources: "

	headerEntries   = "## Entries"
	headerRelated   = "## Related"
	headerFacts     = "## Facts"
	headerSubTopics = "## Sub-topics"
	headerNotes     = "## Notes"
)

type section int

const (
	sectionNone section = iota
	sectionRelated
	sectionFacts
	sectionNotes
	sectionEntries
)

var (
	slugPattern  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	plainPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 ,.()/_-]*$`)
)

type Relation struct {
	Slug   string
	Reason string
}

type Fact struct {
	Text    string
	Sources []string
}

type Topic struct {
	Slug        string
	Description string
	Parent      string
	Related     []Relation
	Facts       []Fact
	Entries     []string
}

type Ref struct {
	Target      string
	Description string
}

type View struct {
	Children []Ref
	Notes    []Ref
}

func Path(slug string) string {
	return layout.Topic(slug)
}

func IndexPath() string {
	return layout.TopicsIndex()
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
	topic.Related = normalizedRelations(topic.Related)
	return topic, nil
}

func parseBody(topic *Topic, body string) {
	current := sectionNone
	for line := range strings.Lines(body) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, parentLine) && strings.HasSuffix(line, linkClose) {
			topic.Parent = strings.TrimSuffix(strings.TrimPrefix(line, parentLine), linkClose)
			continue
		}
		if strings.HasPrefix(line, "#") {
			current = sectionOf(line)
			continue
		}
		item, ok := strings.CutPrefix(line, "- ")
		if ok {
			parseItem(topic, current, strings.TrimSpace(item))
		}
	}
}

func sectionOf(header string) section {
	switch header {
	case headerRelated:
		return sectionRelated
	case headerFacts:
		return sectionFacts
	case headerNotes:
		return sectionNotes
	case headerEntries:
		return sectionEntries
	}
	return sectionNone
}

func parseItem(topic *Topic, current section, item string) {
	switch current {
	case sectionRelated:
		relation, ok := parseRelation(item, topic.Slug)
		if ok {
			topic.Related = append(topic.Related, relation)
		}
	case sectionFacts:
		fact, ok := parseFact(item)
		if ok {
			topic.Facts = append(topic.Facts, fact)
		}
	case sectionNotes:
		target, _, ok := splitLink(item)
		if ok {
			topic.Entries = append(topic.Entries, target)
		}
	case sectionEntries:
		topic.Entries = append(topic.Entries, item)
	case sectionNone:
	}
}

func parseRelation(item, self string) (Relation, bool) {
	target, rest, ok := splitLink(item)
	reason, colon := strings.CutPrefix(rest, ":")
	reason = strings.TrimSpace(reason)
	if !ok || !colon || !ValidSlug(target) || target == self || reason == "" {
		return Relation{}, false
	}
	return Relation{Slug: target, Reason: reason}, true
}

func splitLink(item string) (string, string, bool) {
	inner, ok := strings.CutPrefix(item, linkOpen)
	if !ok {
		return "", "", false
	}
	target, rest, ok := strings.Cut(inner, linkClose)
	if !ok || target == "" {
		return "", "", false
	}
	return target, strings.TrimSpace(rest), true
}

func parseFact(item string) (Fact, bool) {
	index := strings.LastIndex(item, factSource)
	list, closed := strings.CutSuffix(item, ")")
	if index < 0 || !closed {
		return Fact{}, false
	}
	text := strings.TrimSpace(item[:index])
	var sources []string
	for part := range strings.SplitSeq(list[index+len(factSource):], ", ") {
		target, rest, ok := splitLink(strings.TrimSpace(part))
		if ok && rest == "" {
			sources = appendUnique(sources, target)
		}
	}
	if text == "" || len(sources) == 0 {
		return Fact{}, false
	}
	return Fact{Text: text, Sources: sources}, true
}

func (t Topic) Render(view View) []byte {
	front := "---\nname: " + t.Slug + "\ndescription: " + yamlScalar(t.Description) + "\nmetadata:\n  type: topic\n---\n"
	blocks := []string{front}
	if t.Parent != "" {
		blocks = append(blocks, parentLine+t.Parent+linkClose+"\n")
	}
	for _, block := range []string{
		relatedBlock(t.Related),
		factsBlock(t.Facts),
		refsBlock(headerSubTopics, view.Children),
		refsBlock(headerNotes, view.Notes),
	} {
		if block != "" {
			blocks = append(blocks, block)
		}
	}
	return []byte(strings.Join(blocks, "\n"))
}

func relatedBlock(related []Relation) string {
	var lines []string
	for _, relation := range normalizedRelations(related) {
		if reason := oneLine(relation.Reason); reason != "" {
			lines = append(lines, "- "+link(relation.Slug)+": "+reason+"\n")
		}
	}
	return block(headerRelated, lines)
}

func factsBlock(facts []Fact) string {
	var lines []string
	for _, fact := range facts {
		text := oneLine(fact.Text)
		if text == "" || len(fact.Sources) == 0 {
			continue
		}
		links := make([]string, 0, len(fact.Sources))
		for _, source := range fact.Sources {
			links = append(links, link(source))
		}
		lines = append(lines, "- "+text+factSource+strings.Join(links, ", ")+")\n")
	}
	return block(headerFacts, lines)
}

func refsBlock(header string, refs []Ref) string {
	lines := make([]string, 0, len(refs))
	for _, ref := range refs {
		line := "- " + link(ref.Target)
		if description := oneLine(ref.Description); description != "" {
			line += ": " + description
		}
		lines = append(lines, line+"\n")
	}
	return block(header, lines)
}

func block(header string, lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return header + "\n\n" + strings.Join(lines, "")
}

func link(target string) string {
	return linkOpen + target + linkClose
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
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

func normalizedRelations(related []Relation) []Relation {
	sorted := slices.Clone(related)
	slices.SortStableFunc(sorted, func(a, b Relation) int { return strings.Compare(a.Slug, b.Slug) })
	return slices.CompactFunc(sorted, func(a, b Relation) bool { return a.Slug == b.Slug })
}

func appendUnique(list []string, items ...string) []string {
	for _, item := range items {
		if !slices.Contains(list, item) {
			list = append(list, item)
		}
	}
	return list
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
		filePath := path.Join(Dir, dirEntry.Name())
		place := layout.Classify(filePath)
		if place.Kind != layout.KindTopic || !dirEntry.Type().IsRegular() {
			continue
		}
		slug := place.Name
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
