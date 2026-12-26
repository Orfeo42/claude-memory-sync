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
	SlugPrefix string
	ClaudeDir  string
	StateDir   string
	ConfigPath string
	Interval   time.Duration

	KnowledgeMirror bool
}

type ClientConfig struct {
	Client  synclist.Client
	Missing bool
}

func ReadClientConfig(cfg Config) (ClientConfig, error) {
	path := cfg.ConfigPath
	data, err := os.ReadFile(path)
	if err == nil {
		client, parseErr := synclist.ParseClient(data)
		if parseErr != nil {
			return ClientConfig{}, domain.Error(parseErr, "parse sync config", slog.String("path", path))
		}
		return ClientConfig{Client: client}, nil
	}
	if !os.IsNotExist(err) {
		return ClientConfig{}, domain.Error(err, "read sync config", slog.String("path", path))
	}

	client := synclist.DefaultClient()
	if cfg.ClaudeDir != "" {
		root := client.Roots[synclist.DefaultRootName]
		root.Path = cfg.ClaudeDir
		client.Roots[synclist.DefaultRootName] = root
	}
	return ClientConfig{Client: client, Missing: true}, nil
}

func (a *Agent) loadClientConfig(ctx context.Context) (synclist.Client, error) {
	read, err := ReadClientConfig(a.cfg)
	if err != nil || !read.Missing {
		return read.Client, err
	}

	path := a.cfg.ConfigPath
	defaults, err := read.Client.Marshal()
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
	return read.Client, nil
}
