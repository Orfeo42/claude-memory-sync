package syncer

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"claude-memory-sync/internal/manifest"
	"claude-memory-sync/internal/projectslug"
	"claude-memory-sync/internal/synclist"
)

type scanResult struct {
	send    manifest.Manifest
	receive manifest.Manifest
	paths   map[string]string
}

type scanner struct {
	name       string
	dir        string
	root       synclist.Root
	slugPrefix string
	result     *scanResult
}

func scanLocal(roots rootSet) (scanResult, error) {
	result := scanResult{send: manifest.Manifest{}, receive: manifest.Manifest{}, paths: map[string]string{}}
	for _, name := range roots.client.RootNames() {
		s := &scanner{
			name:       name,
			dir:        roots.paths[name],
			root:       roots.client.Roots[name],
			slugPrefix: roots.slugPrefix,
			result:     &result,
		}
		if _, err := os.Lstat(s.dir); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err := filepath.WalkDir(s.dir, s.visit); err != nil {
			return scanResult{}, fmt.Errorf("scan %s: %w", s.dir, err)
		}
	}
	return result, nil
}

func (s *scanner) visit(path string, d fs.DirEntry, err error) error {
	if err != nil {
		return err
	}
	if path == s.dir {
		return nil
	}

	rel, err := filepath.Rel(s.dir, path)
	if err != nil {
		return err
	}
	rel = filepath.ToSlash(rel)

	switch {
	case d.Type()&fs.ModeSymlink != 0:
		if s.mayContain(rel) {
			slog.Warn("skipping symlink", slog.String("path", path))
		}
		return nil
	case d.IsDir():
		return s.visitDir(rel)
	case d.Type().IsRegular():
		return s.visitFile(path, rel, d)
	default:
		return nil
	}
}

func (s *scanner) mayContain(rel string) bool {
	return s.root.Send.MayContain(rel) || s.root.Receive.MayContain(rel)
}

func (s *scanner) visitDir(rel string) error {
	if !s.mayContain(rel) {
		return fs.SkipDir
	}
	if s.root.Kind != synclist.KindClaude {
		return nil
	}

	slug, isProjectDir := strings.CutPrefix(rel, projectsPrefix)
	if !isProjectDir || strings.Contains(slug, "/") {
		return nil
	}
	if _, ok := projectslug.Key(slug, s.slugPrefix); !ok {
		slog.Warn("skipping project slug not matching prefix",
			slog.String("slug", slug),
			slog.String("prefix", s.slugPrefix),
		)
		return fs.SkipDir
	}
	return nil
}

func (s *scanner) visitFile(path, rel string, d fs.DirEntry) error {
	inSend := s.root.Send.Match(rel)
	inReceive := s.root.Receive.Match(rel)
	if !inSend && !inReceive {
		return nil
	}

	nsPath := synclist.Namespace(s.name, synclist.KindPlain, rel)
	if s.root.Kind == synclist.KindClaude {
		claudePath, ok := namespacePath(rel, s.slugPrefix)
		if !ok {
			return nil
		}
		nsPath = claudePath
	}

	info, err := d.Info()
	if err != nil {
		return fmt.Errorf("file info %s: %w", path, err)
	}
	sum, err := manifest.HashFile(path)
	if err != nil {
		return fmt.Errorf("hash %s: %w", path, err)
	}

	entry := manifest.Entry{Path: nsPath, SHA256: sum, Size: info.Size()}
	if inSend {
		s.result.send = append(s.result.send, entry)
	}
	if inReceive {
		s.result.receive = append(s.result.receive, entry)
	}
	s.result.paths[nsPath] = path
	return nil
}
