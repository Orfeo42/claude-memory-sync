package archive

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

const noteExtension = ".md"

type note struct {
	file    string
	content []byte
	doc     frontmatter.Document
}

func (n note) slugs() []string {
	return noteSlugs(n.file, n.doc)
}

func noteSlugs(file string, doc frontmatter.Document) []string {
	slugs := []string{strings.TrimSuffix(file, noteExtension)}
	if doc.Name != "" {
		slugs = append(slugs, doc.Name)
	}
	return slugs
}

func rewriteLinks(workDir string, rec Record) ([]string, error) {
	root, err := os.OpenRoot(workDir)
	if err != nil {
		return nil, domain.Error(err, "open work tree failed")
	}
	defer root.Close()

	olds, err := archivedSlugs(root, rec)
	if err != nil {
		return nil, err
	}
	notes, err := readNotes(root, rec)
	if err != nil {
		return nil, err
	}
	olds = slices.DeleteFunc(olds, func(slug string) bool {
		return slices.ContainsFunc(notes, func(other note) bool { return slices.Contains(other.slugs(), slug) })
	})
	if len(olds) == 0 {
		return nil, nil
	}

	replacement, hasReplacement := replacementOf(rec, notes)
	var changed []string
	for _, other := range notes {
		body := other.doc.Body
		var updated string
		if hasReplacement && other.file != replacement.file {
			updated = notelinks.Retarget(body, olds, replacement.slug())
		} else {
			updated = notelinks.Unlink(body, olds)
		}
		if updated == body {
			continue
		}
		front := other.content[:len(other.content)-len(body)]
		notePath := layout.Note(rec.Project, other.file)
		if err := root.WriteFile(notePath, append(slices.Clone(front), updated...), 0o600); err != nil {
			return nil, domain.Error(err, "write memory entry failed", slog.String("path", notePath))
		}
		changed = append(changed, notePath)
	}
	slices.Sort(changed)
	return changed, nil
}

func archivedSlugs(root *os.Root, rec Record) ([]string, error) {
	archived, err := root.ReadFile(Path(rec.Project, rec.File))
	if err != nil {
		return nil, domain.Error(err, "read archive entry failed", slog.String("project", rec.Project), slog.String("file", rec.File))
	}
	body, err := Body(archived)
	if err != nil {
		return nil, domain.WrapError(err, slog.String("project", rec.Project), slog.String("file", rec.File))
	}
	doc, _ := frontmatter.Parse(body)
	return noteSlugs(rec.File, doc), nil
}

func (n note) slug() string {
	if n.doc.Name != "" {
		return n.doc.Name
	}
	return strings.TrimSuffix(n.file, noteExtension)
}

func replacementOf(rec Record, notes []note) (note, bool) {
	if rec.Reason != ReasonSuperseded && rec.Reason != ReasonDuplicate {
		return note{}, false
	}
	for _, other := range notes {
		if other.file == rec.Detail {
			return other, true
		}
	}
	return note{}, false
}

func readNotes(root *os.Root, rec Record) ([]note, error) {
	dir := layout.NotesDir(rec.Project)
	entries, err := fs.ReadDir(root.FS(), dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, domain.Error(err, "read memory directory failed", slog.String("project", rec.Project))
	}

	var notes []note
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), noteExtension) || entry.Name() == rec.File {
			continue
		}
		content, err := root.ReadFile(path.Join(dir, entry.Name()))
		if err != nil {
			return nil, domain.Error(err, "read memory entry failed", slog.String("file", entry.Name()))
		}
		doc, _ := frontmatter.Parse(content)
		notes = append(notes, note{file: entry.Name(), content: content, doc: doc})
	}
	return notes, nil
}

func RewriteAllLinks(workDir string) ([]string, error) {
	root, err := os.OpenRoot(workDir)
	if err != nil {
		return nil, domain.Error(err, "open work tree failed")
	}
	defer root.Close()

	var changed []string
	err = fs.WalkDir(root.FS(), layout.ArchiveDir(), func(p string, entry fs.DirEntry, walkErr error) error {
		if errors.Is(walkErr, fs.ErrNotExist) {
			return nil
		}
		if walkErr != nil {
			return domain.Error(walkErr, "walk archive failed", slog.String("path", p))
		}
		if entry.IsDir() || layout.Classify(p).Kind != layout.KindArchivedNote {
			return nil
		}
		rewritten, err := rewriteLinksOfArchivedEntry(root, workDir, p)
		changed = append(changed, rewritten...)
		return err
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(changed)
	return slices.Compact(changed), nil
}

func rewriteLinksOfArchivedEntry(root *os.Root, workDir, archivedPath string) ([]string, error) {
	data, err := root.ReadFile(archivedPath)
	if err != nil {
		return nil, domain.Error(err, "read archive entry failed", slog.String("path", archivedPath))
	}
	rec, err := Read(data)
	if errors.Is(err, ErrMalformedHeader) {
		return nil, nil
	}
	if err != nil {
		return nil, domain.WrapError(err, slog.String("path", archivedPath))
	}
	place := layout.Classify(archivedPath)
	rec.Project, rec.File = place.Project, place.File
	return rewriteLinks(workDir, rec)
}
