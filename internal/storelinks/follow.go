package storelinks

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"slices"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/notelinks"
)

const (
	markdownExtension = ".md"
	fileMode          = 0o600
)

const (
	tierSameProject = iota
	tierGlobal
	tierOtherProject
)

type Replacement struct {
	Project string
	Names   []string
	Target  string
}

type liveFile struct {
	entry   Entry
	content []byte
	body    string
}

func Names(file string, content []byte) []string {
	names := []string{strings.TrimSuffix(file, markdownExtension)}
	doc, _ := frontmatter.Parse(content)
	if doc.Name != "" && doc.Name != names[0] {
		names = append(names, doc.Name)
	}
	return names
}

func Follow(workDir string, replacements []Replacement) ([]string, error) {
	if len(replacements) == 0 {
		return nil, nil
	}
	root, err := os.OpenRoot(workDir)
	if err != nil {
		return nil, domain.Error(err, "open work tree failed")
	}
	defer root.Close()

	files, err := readLiveFiles(root)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(files))
	for _, file := range files {
		entries = append(entries, file.entry)
	}
	index := NewIndex(entries)

	var changed []string
	for _, file := range files {
		body := file.body
		for _, replacement := range replacements {
			body = follow(body, file.entry, replacement, entries, index)
		}
		if body == file.body {
			continue
		}
		front := file.content[:len(file.content)-len(file.body)]
		if err := root.WriteFile(file.entry.ID, append(slices.Clone(front), body...), fileMode); err != nil {
			return nil, domain.Error(err, "write knowledge file failed", slog.String("path", file.entry.ID))
		}
		changed = append(changed, file.entry.ID)
	}
	slices.Sort(changed)
	return changed, nil
}

func readLiveFiles(root *os.Root) ([]liveFile, error) {
	var files []liveFile
	err := fs.WalkDir(root.FS(), layout.KnowledgeDir(), func(p string, entry fs.DirEntry, walkErr error) error {
		if errors.Is(walkErr, fs.ErrNotExist) {
			return nil
		}
		if walkErr != nil {
			return domain.Error(walkErr, "walk knowledge failed", slog.String("path", p))
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		place := layout.Classify(p)
		switch place.Kind {
		case layout.KindInstructions, layout.KindRule, layout.KindSkill, layout.KindAgent, layout.KindNote:
		default:
			return nil
		}
		content, err := root.ReadFile(p)
		if err != nil {
			return domain.Error(err, "read knowledge file failed", slog.String("path", p))
		}
		doc, _ := frontmatter.Parse(content)
		stem := place.Name
		if stem == "" {
			stem = strings.TrimSuffix(path.Base(p), markdownExtension)
		}
		name := doc.Name
		if name == "" {
			name = stem
		}
		files = append(files, liveFile{
			entry:   Entry{ID: p, Project: place.Project, Name: name, Stem: stem},
			content: content,
			body:    doc.Body,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

func tier(from, project string) int {
	switch project {
	case from:
		return tierSameProject
	case "":
		return tierGlobal
	}
	return tierOtherProject
}

func follow(body string, linking Entry, replacement Replacement, entries []Entry, index Index) string {
	removedTier := tier(linking.Project, replacement.Project)
	olds := slices.DeleteFunc(slices.Clone(replacement.Names), func(old string) bool {
		return slices.ContainsFunc(entries, func(live Entry) bool {
			return (live.Name == old || live.Stem == old) && tier(linking.Project, live.Project) <= removedTier
		})
	})
	if len(olds) == 0 {
		return body
	}
	if replacement.Target == "" || replacement.Target == linking.ID {
		return notelinks.Unlink(body, olds)
	}
	position := slices.IndexFunc(entries, func(live Entry) bool { return live.ID == replacement.Target })
	if position < 0 {
		return body
	}
	for _, name := range []string{entries[position].Name, entries[position].Stem} {
		ids, _ := index.Resolve(linking.Project, name)
		if len(ids) == 1 && ids[0] == replacement.Target {
			return notelinks.Retarget(body, olds, name)
		}
	}
	return body
}
