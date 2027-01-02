package extractstore

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

const (
	tempLifetime    = 24 * time.Hour
	markerPathParts = 3
)

func (s Store) Delete(ctx context.Context, id string) error {
	key, err := s.resolve(ctx, id)
	if err != nil {
		return err
	}
	return s.tombstone(key)
}

func (s Store) DeleteProject(ctx context.Context, project string) (int, error) {
	if !validProject(project) {
		return 0, domain.Error(domain.ErrValidation, "project name is not allowed", slog.String("project", project))
	}
	keys, err := s.keys(ctx)
	if err != nil {
		return 0, err
	}
	deleted := 0
	for _, key := range keys {
		if err := ctx.Err(); err != nil {
			return deleted, domain.WrapError(err)
		}
		if key.Project != project {
			continue
		}
		if err := s.tombstone(key); err != nil {
			return deleted, err
		}
		deleted++
	}
	return deleted, nil
}

func (s Store) DeletedKeys(ctx context.Context) ([]Key, error) {
	keys := []Key{}
	err := fs.WalkDir(os.DirFS(s.Dir), ".", func(path string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		parts := strings.Split(path, "/")
		if entry.IsDir() || len(parts) != markerPathParts {
			return nil
		}
		session, marked := strings.CutSuffix(parts[2], markerSuffix)
		key := Key{Machine: parts[0], Project: parts[1], Session: session}
		if marked && key.Validate() == nil {
			keys = append(keys, key)
		}
		return nil
	})
	if err != nil {
		return nil, domain.Error(err, "read deletion markers failed", slog.String("path", s.Dir))
	}
	return keys, nil
}

func (s Store) Expire(ctx context.Context, before time.Time) (int, error) {
	if err := s.removeStaleTemps(time.Now().Add(-tempLifetime)); err != nil {
		return 0, err
	}
	keys, err := s.keys(ctx)
	if err != nil {
		return 0, err
	}
	expired := 0
	for _, key := range keys {
		if err := ctx.Err(); err != nil {
			return expired, domain.WrapError(err)
		}
		err := gitutil.WithFileLock(s.lockPath(key.Machine), func() error {
			stored, err := s.load(ctx, key)
			if err != nil || stored.touched.IsZero() || !stored.touched.Before(before) {
				return err
			}
			if err := os.RemoveAll(s.sessionDir(key)); err != nil {
				return domain.Error(err, "remove expired session failed", slog.String("session", key.Session))
			}
			expired++
			return nil
		})
		if err != nil {
			return expired, err
		}
	}
	return expired, nil
}

func (s Store) removeStaleTemps(before time.Time) error {
	temps, err := filepath.Glob(filepath.Join(s.Dir, tempPattern))
	if err != nil {
		return domain.Error(err, "list temp files failed")
	}
	for _, temp := range temps {
		info, err := os.Lstat(temp)
		if err == nil && info.ModTime().Before(before) {
			err = os.Remove(temp)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return domain.Error(err, "remove stale temp file failed", slog.String("path", temp))
		}
	}
	return nil
}

func (s Store) tombstone(key Key) error {
	return gitutil.WithFileLock(s.lockPath(key.Machine), func() error {
		dir := s.sessionDir(key)
		if err := os.WriteFile(dir+markerSuffix, nil, filePerm); err != nil {
			return domain.Error(err, "write deletion marker failed", slog.String("session", key.Session))
		}
		if err := os.RemoveAll(dir); err != nil {
			return domain.Error(err, "remove session failed", slog.String("session", key.Session))
		}
		return nil
	})
}
