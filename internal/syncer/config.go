package syncer

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/synclist"
)

type Config struct {
	ServerURL  string
	Token      string
	ClientID   string
	SlugPrefix string
	ClaudeDir  string
	StateDir   string
	ConfigPath string
	Interval   time.Duration

	KnowledgeMirror bool
}

func (a *Agent) loadClientConfig(ctx context.Context) (synclist.Client, error) {
	path := a.cfg.ConfigPath
	data, err := os.ReadFile(path)
	if err == nil {
		client, parseErr := synclist.ParseClient(data)
		if parseErr != nil {
			return synclist.Client{}, domain.Error(parseErr, "parse sync config", slog.String("path", path))
		}
		return client, nil
	}
	if !os.IsNotExist(err) {
		return synclist.Client{}, domain.Error(err, "read sync config", slog.String("path", path))
	}

	client := synclist.DefaultClient()
	if a.cfg.ClaudeDir != "" {
		root := client.Roots[synclist.DefaultRootName]
		root.Path = a.cfg.ClaudeDir
		client.Roots[synclist.DefaultRootName] = root
	}
	defaults, err := client.Marshal()
	if err != nil {
		return synclist.Client{}, domain.Error(err, "marshal default sync config", slog.String("path", path))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return synclist.Client{}, domain.Error(err, "create sync config dir", slog.String("path", path))
	}
	if err := os.WriteFile(path, defaults, 0o600); err != nil {
		return synclist.Client{}, domain.Error(err, "write default sync config", slog.String("path", path))
	}
	slog.InfoContext(ctx, "created default sync config", slog.String("path", path))
	return client, nil
}
