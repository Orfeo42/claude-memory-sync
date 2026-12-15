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
	"claude-memory-sync/internal/synclist"
)

type scanResult struct {
	send    manifest.Manifest
	receive manifest.Manifest
	paths   map[string]string
}

type scanner struct {
	claudeDir  string
	slugPrefix string
	client     synclist.Client
	result     scanResult
}

func scanLocal(claudeDir, slugPrefix string, client synclist.Client) (scanResult, error) {
	s := &scanner{
		claudeDir:  claudeDir,
		slugPrefix: slugPrefix,
		client:     client,
		result:     scanResult{send: manifest.Manifest{}, receive: manifest.Manifest{}, paths: map[string]string{}},
	}
	if _, err := os.Lstat(claudeDir); errors.Is(err, fs.ErrNotExist) {
		return s.result, nil
	}
	if err := filepath.WalkDir(claudeDir, s.visit); err != nil {
		return scanResult{}, fmt.Errorf("scan %s: %w", claudeDir, err)
	}
	return s.result, nil
}

func (s *scanner) visit(path string, d fs.DirEntry, err error) error {
	if err != nil {
		return err
	}
	if path == s.claudeDir {
		return nil
	}

	rel, err := filepath.Rel(s.claudeDir, path)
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
	return s.client.Send.MayContain(rel) || s.client.Receive.MayContain(rel)
}

func (s *scanner) visitDir(rel string) error {
	if !s.mayContain(rel) {
		return fs.SkipDir
	}

	slug, isProjectDir := strings.CutPrefix(rel, projectsPrefix)
	if !isProjectDir || strings.Contains(slug, "/") {
		return nil
	}
	if _, ok := canonicalKey(slug, s.slugPrefix); !ok {
		slog.Warn("skipping project slug not matching prefix",
			slog.String("slug", slug),
			slog.String("prefix", s.slugPrefix),
		)
		return fs.SkipDir
	}
	return nil
}

func (s *scanner) visitFile(path, rel string, d fs.DirEntry) error {
	inSend := s.client.Send.Match(rel)
	inReceive := s.client.Receive.Match(rel)
	if !inSend && !inReceive {
		return nil
	}

	nsPath, ok := namespacePath(rel, s.slugPrefix)
	if !ok {
		return nil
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
