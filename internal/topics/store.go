package topics

import (
	"bytes"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"slices"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/layout"
)

type store struct {
	root      *os.Root
	topics    map[string]Topic
	origSlugs map[string]bool
	deleted   []string
}

func openStore(workDir string) (*store, error) {
	root, err := os.OpenRoot(workDir)
	if err != nil {
		return nil, domain.Error(err, "open work tree failed")
	}
	topics, err := loadRoot(root)
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}

	origSlugs := map[string]bool{}
	for slug := range topics {
		origSlugs[slug] = true
	}
	return &store{root: root, topics: topics, origSlugs: origSlugs}, nil
}

func (s *store) exists(filePath string) bool {
	_, err := s.root.Stat(filePath)
	return err == nil
}

func (s *store) noteDescription(notePath string) string {
	content, err := s.root.ReadFile(notePath)
	if err != nil {
		return ""
	}
	doc, err := frontmatter.Parse(content)
	if err != nil || !doc.Present {
		return ""
	}
	return oneLine(doc.Description)
}

func (s *store) view(topic Topic, children map[string][]string) View {
	var view View
	for _, child := range children[topic.Slug] {
		view.Children = append(view.Children, Ref{Target: child, Description: s.topics[child].Description})
	}
	for _, entry := range topic.Entries {
		view.Notes = append(view.Notes, Ref{Target: entry, Description: s.noteDescription(entry)})
	}
	return view
}

func (s *store) write(filePath string, content []byte) (bool, error) {
	existing, err := s.root.ReadFile(filePath)
	if err == nil && bytes.Equal(existing, content) {
		return false, nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, domain.Error(err, "read topic file failed", slog.String("path", filePath))
	}
	if err := s.root.MkdirAll(layout.TopicsDir(), 0o750); err != nil {
		return false, domain.Error(err, "create topics directory failed")
	}
	if err := s.root.WriteFile(filePath, content, 0o600); err != nil {
		return false, domain.Error(err, "write topic file failed", slog.String("path", filePath))
	}
	return true, nil
}

func (s *store) writePages() ([]string, error) {
	children := childrenOf(s.topics)
	var paths []string
	for _, slug := range slices.Sorted(maps.Keys(s.topics)) {
		topic := s.topics[slug]
		changed, err := s.write(Path(slug), topic.Render(s.view(topic, children)))
		if err != nil {
			return nil, err
		}
		if changed {
			paths = append(paths, Path(slug))
		}
	}
	return paths, nil
}

func (s *store) removeGone() ([]string, error) {
	var paths []string
	for slug := range s.origSlugs {
		if _, ok := s.topics[slug]; ok {
			continue
		}
		if err := s.root.Remove(Path(slug)); err != nil {
			return nil, domain.Error(err, "remove topic file failed", slog.String("slug", slug))
		}
		paths = append(paths, Path(slug))
	}
	return paths, nil
}

func (s *store) writeIndex() ([]string, error) {
	if len(s.topics) > 0 {
		changed, err := s.write(IndexPath(), Index(s.topics))
		if err != nil || !changed {
			return nil, err
		}
		return []string{IndexPath()}, nil
	}
	err := s.root.Remove(IndexPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, domain.Error(err, "remove topic index failed")
	}
	return []string{IndexPath()}, nil
}

func (s *store) finish() ([]string, error) {
	s.deleted = settle(s.topics)
	dropDanglingRelations(s.topics)

	paths := []string{}
	for _, write := range []func() ([]string, error){s.writePages, s.removeGone, s.writeIndex} {
		written, err := write()
		if err != nil {
			return nil, err
		}
		paths = append(paths, written...)
	}
	slices.Sort(paths)
	return slices.Compact(paths), nil
}

func settle(topics map[string]Topic) []string {
	var deleted []string
	for {
		hasChild := map[string]bool{}
		for _, topic := range topics {
			hasChild[topic.Parent] = true
		}
		removed := false
		for slug, topic := range topics {
			if len(topic.Entries) > 0 || len(topic.Facts) > 0 || hasChild[slug] {
				continue
			}
			delete(topics, slug)
			deleted = append(deleted, slug)
			removed = true
		}
		if !removed {
			break
		}
	}
	slices.Sort(deleted)
	return deleted
}

func dropDanglingRelations(topics map[string]Topic) {
	for slug, topic := range topics {
		topic.Related = slices.DeleteFunc(slices.Clone(topic.Related), func(relation Relation) bool {
			_, ok := topics[relation.Slug]
			return !ok
		})
		topics[slug] = topic
	}
}

func Roots(all map[string]Topic) []string {
	roots := []string{}
	for slug, topic := range all {
		if _, ok := all[topic.Parent]; topic.Parent == "" || !ok {
			roots = append(roots, slug)
		}
	}
	slices.Sort(roots)
	return roots
}

func reaches(topics map[string]Topic, from, target string) bool {
	current := from
	for range len(topics) + 1 {
		if current == "" {
			return false
		}
		if current == target {
			return true
		}
		current = topics[current].Parent
	}
	return true
}

func Repath(workDir, oldPath, newPath string) ([]string, error) {
	s, err := openStore(workDir)
	if err != nil {
		return nil, err
	}
	defer s.root.Close()

	for slug, topic := range s.topics {
		topic.Entries = repathEntries(topic.Entries, oldPath, newPath)
		topic.Facts = repathFacts(topic.Facts, oldPath, newPath)
		s.topics[slug] = topic
	}
	return s.finish()
}

func repathEntries(entries []string, oldPath, newPath string) []string {
	if !slices.Contains(entries, oldPath) {
		return entries
	}
	kept := slices.DeleteFunc(slices.Clone(entries), func(entry string) bool { return entry == oldPath })
	if newPath != "" {
		kept = append(kept, newPath)
	}
	return normalized(kept)
}

func repathFacts(facts []Fact, oldPath, newPath string) []Fact {
	var out []Fact
	for _, fact := range facts {
		var sources []string
		for _, source := range fact.Sources {
			switch {
			case source != oldPath:
				sources = appendUnique(sources, source)
			case newPath != "":
				sources = appendUnique(sources, newPath)
			}
		}
		if len(sources) > 0 {
			out = append(out, Fact{Text: fact.Text, Sources: sources})
		}
	}
	return out
}

func Rebuild(workDir string) ([]string, error) {
	s, err := openStore(workDir)
	if err != nil {
		return nil, err
	}
	defer s.root.Close()

	return s.finish()
}

func Prune(workDir string) ([]string, error) {
	s, err := openStore(workDir)
	if err != nil {
		return nil, err
	}
	defer s.root.Close()

	for slug, topic := range s.topics {
		topic.Entries = slices.DeleteFunc(slices.Clone(topic.Entries), func(entry string) bool { return !s.exists(entry) })
		s.topics[slug] = topic
	}
	return s.finish()
}
