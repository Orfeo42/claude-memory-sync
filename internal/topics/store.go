package topics

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"slices"

	"claude-memory-sync/internal/domain"
)

type store struct {
	root    *os.Root
	topics  map[string]Topic
	orig    map[string][]byte
	deleted []string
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

	orig := map[string][]byte{}
	for slug, topic := range topics {
		orig[slug] = topic.Marshal()
	}
	return &store{root: root, topics: topics, orig: orig}, nil
}

func (s *store) exists(filePath string) bool {
	_, err := s.root.Stat(filePath)
	return err == nil
}

func (s *store) finish() ([]string, error) {
	s.deleted = settle(s.topics)

	paths := []string{}
	for slug, topic := range s.topics {
		content := topic.Marshal()
		if bytes.Equal(s.orig[slug], content) {
			continue
		}
		if err := s.root.MkdirAll(Dir, 0o750); err != nil {
			return nil, domain.Error(err, "create topics directory failed")
		}
		if err := s.root.WriteFile(Path(slug), content, 0o600); err != nil {
			return nil, domain.Error(err, "write topic file failed", slog.String("slug", slug))
		}
		paths = append(paths, Path(slug))
	}
	for slug := range s.orig {
		if _, ok := s.topics[slug]; ok {
			continue
		}
		if err := s.root.Remove(Path(slug)); err != nil {
			return nil, domain.Error(err, "remove topic file failed", slog.String("slug", slug))
		}
		paths = append(paths, Path(slug))
	}

	slices.Sort(paths)
	return paths, nil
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
			if len(topic.Entries) > 0 || hasChild[slug] {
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
		if !slices.Contains(topic.Entries, oldPath) {
			continue
		}
		entries := slices.DeleteFunc(slices.Clone(topic.Entries), func(entry string) bool { return entry == oldPath })
		if newPath != "" {
			entries = append(entries, newPath)
		}
		topic.Entries = normalized(entries)
		s.topics[slug] = topic
	}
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
