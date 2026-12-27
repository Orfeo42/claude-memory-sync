package lessons

import (
	"cmp"
	"errors"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/layout"
)

const (
	ruleTitleRunes         = 1500
	instructionsTitleRunes = 3000
	minPassageRunes        = 40
	minWordRunes           = 3
	wordEdges              = ".-"
	titleSeparator         = "; "

	bm25K1         = 1.2
	bm25B          = 0.75
	bm25Smoothing  = 0.5
	bm25Saturation = bm25K1 + 1
)

var (
	wordPattern     = regexp.MustCompile(`[\p{L}\p{Nd}_.\-]+`)
	headingPattern  = regexp.MustCompile(`^#{1,6}\s+(.*)$`)
	listItemPattern = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+`)
	leadInPattern   = regexp.MustCompile(`^\s*(?:(?:[-*+]|\d+[.)])\s+)?\*\*(.+?)\*\*`)
)

type Known struct {
	titles   []knownTitle
	passages []knownPassage
}

type knownTitle struct {
	kind    layout.Kind
	name    string
	summary string
}

type knownPassage struct {
	file   string
	text   string
	words  map[string]int
	length int
}

type scoredPassage struct {
	passage knownPassage
	score   float64
}

func ReadKnown(workDir, project string) (Known, error) {
	known := Known{}
	if err := addNotes(&known, workDir, project); err != nil {
		return Known{}, err
	}
	if err := addRules(&known, workDir); err != nil {
		return Known{}, err
	}
	if err := addSkills(&known, workDir); err != nil {
		return Known{}, err
	}

	content, err := readStoreFile(workDir, layout.Instructions())
	if err != nil {
		return Known{}, err
	}
	if content != nil {
		doc := addPassages(&known, layout.Instructions(), content)
		known.titles = append(known.titles, knownTitle{kind: layout.KindInstructions, summary: outline(doc.Body, false, instructionsTitleRunes)})
	}

	slices.SortFunc(known.titles, func(a, b knownTitle) int {
		return cmp.Or(cmp.Compare(a.kind, b.kind), cmp.Compare(a.name, b.name))
	})
	return known, nil
}

func addNotes(known *Known, workDir, project string) error {
	projects, err := readStoreDir(workDir, layout.ProjectsDir())
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(projects, func(dir fs.DirEntry) bool { return dir.IsDir() && dir.Name() == project }) {
		return nil
	}
	notes, err := readStoreDir(workDir, layout.NotesDir(project))
	if err != nil {
		return err
	}
	for _, entry := range notes {
		file := layout.Note(project, entry.Name())
		place := layout.Classify(file)
		if place.Kind != layout.KindNote {
			continue
		}
		content, err := readStoreFile(workDir, file)
		if err != nil {
			return err
		}
		if content == nil {
			continue
		}
		doc := addPassages(known, file, content)
		known.titles = append(known.titles, knownTitle{kind: place.Kind, name: place.Name, summary: doc.Summary()})
	}
	return nil
}

func addRules(known *Known, workDir string) error {
	rules, err := readStoreDir(workDir, layout.RulesDir())
	if err != nil {
		return err
	}
	for _, entry := range rules {
		file := layout.Rule(entry.Name())
		place := layout.Classify(file)
		if place.Kind != layout.KindRule {
			continue
		}
		content, err := readStoreFile(workDir, file)
		if err != nil {
			return err
		}
		if content == nil {
			continue
		}
		doc := addPassages(known, file, content)
		known.titles = append(known.titles, knownTitle{kind: place.Kind, name: place.Name, summary: outline(doc.Body, true, ruleTitleRunes)})
	}
	return nil
}

func addSkills(known *Known, workDir string) error {
	skills, err := readStoreDir(workDir, layout.SkillsDir())
	if err != nil {
		return err
	}
	for _, dir := range skills {
		if !dir.IsDir() {
			continue
		}
		file := layout.Skill(dir.Name())
		content, err := readStoreFile(workDir, file)
		if err != nil {
			return err
		}
		if content == nil {
			continue
		}
		doc := addPassages(known, file, content)
		known.titles = append(known.titles, knownTitle{kind: layout.KindSkill, name: dir.Name(), summary: doc.Summary()})
	}
	return nil
}

func (k Known) Titles() string {
	var out strings.Builder
	for _, title := range k.titles {
		out.WriteString("- " + string(title.kind))
		if title.name != "" {
			out.WriteString(" " + title.name)
		}
		out.WriteString(": " + title.summary + "\n")
	}
	return out.String()
}

func (k Known) related(l Lesson, n int) []knownPassage {
	query := slices.Compact(slices.Sorted(slices.Values(words(l.Description + "\n" + l.Text))))

	total := 0
	containing := map[string]int{}
	for _, passage := range k.passages {
		total += passage.length
		for _, word := range query {
			if passage.words[word] > 0 {
				containing[word]++
			}
		}
	}

	var scored []scoredPassage
	for _, passage := range k.passages {
		score := 0.0
		for _, word := range query {
			count := float64(passage.words[word])
			if count == 0 {
				continue
			}
			frequency := float64(containing[word])
			rarity := math.Log1p((float64(len(k.passages)) - frequency + bm25Smoothing) / (frequency + bm25Smoothing))
			relativeLength := float64(passage.length) * float64(len(k.passages)) / float64(total)
			score += rarity * count * bm25Saturation / (count + bm25K1*(1-bm25B+bm25B*relativeLength))
		}
		if score > 0 {
			scored = append(scored, scoredPassage{passage: passage, score: score})
		}
	}

	slices.SortStableFunc(scored, func(a, b scoredPassage) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.passage.file, b.passage.file))
	})

	top := scored[:min(n, len(scored))]
	best := make([]knownPassage, 0, len(top))
	for _, item := range top {
		best = append(best, item.passage)
	}
	return best
}

func addPassages(known *Known, file string, content []byte) frontmatter.Document {
	doc, err := frontmatter.Parse(content)
	if err != nil && !errors.Is(err, frontmatter.ErrToolShaped) {
		doc = frontmatter.Document{Body: string(content)}
	}

	var block []string
	flush := func() {
		text := strings.TrimSpace(strings.Join(block, "\n"))
		block = nil
		if utf8.RuneCountInString(text) < minPassageRunes {
			return
		}
		passage := knownPassage{file: file, text: text, words: map[string]int{}}
		for _, word := range words(text) {
			passage.words[word]++
			passage.length++
		}
		known.passages = append(known.passages, passage)
	}
	for line := range strings.Lines(doc.Body) {
		line = strings.TrimRight(line, "\r\n")
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		if headingPattern.MatchString(line) || listItemPattern.MatchString(line) {
			flush()
		}
		block = append(block, line)
	}
	flush()
	return doc
}

func words(text string) []string {
	var found []string
	for _, match := range wordPattern.FindAllString(strings.ToLower(text), -1) {
		word := strings.Trim(match, wordEdges)
		if utf8.RuneCountInString(word) >= minWordRunes {
			found = append(found, word)
		}
	}
	return found
}

func outline(body string, headings bool, limit int) string {
	var parts []string
	fenced := false
	for line := range strings.Lines(body) {
		line = strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if heading := headingPattern.FindStringSubmatch(line); heading != nil {
			if headings {
				parts = append(parts, strings.TrimSpace(heading[1]))
			}
			continue
		}
		if leadIn := leadInPattern.FindStringSubmatch(line); leadIn != nil {
			parts = append(parts, strings.TrimSpace(leadIn[1]))
		}
	}
	runes := []rune(strings.Join(parts, titleSeparator))
	return string(runes[:min(limit, len(runes))])
}

func readStoreDir(workDir, dir string) ([]fs.DirEntry, error) {
	full := filepath.Join(workDir, filepath.FromSlash(dir))
	info, err := os.Lstat(full)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, domain.Error(err, "lstat store dir", slog.String("dir", dir))
	}
	if !info.IsDir() {
		return nil, nil
	}
	entries, err := os.ReadDir(full)
	if err != nil {
		return nil, domain.Error(err, "read store dir", slog.String("dir", dir))
	}
	return entries, nil
}

func readStoreFile(workDir, file string) ([]byte, error) {
	full := filepath.Join(workDir, filepath.FromSlash(file))
	info, err := os.Lstat(full)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, domain.Error(err, "lstat store file", slog.String("path", file))
	}
	if !info.Mode().IsRegular() {
		return nil, nil
	}
	content, err := os.ReadFile(full)
	if err != nil {
		return nil, domain.Error(err, "read store file", slog.String("path", file))
	}
	return content, nil
}
