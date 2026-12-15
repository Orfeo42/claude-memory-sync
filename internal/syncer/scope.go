package syncer

import (
	"log/slog"
	"os"
	"path/filepath"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/manifest"
	"claude-memory-sync/internal/synclist"
)

type scope struct {
	client     synclist.Client
	server     *synclist.Rules
	slugPrefix string
}

func (s scope) contains(nsPath string) bool {
	rel, err := localRel(nsPath, s.slugPrefix)
	if err != nil {
		return true
	}
	if s.server != nil && !s.server.Match(nsPath) {
		return false
	}
	return s.client.Receive.Match(rel)
}

func (s scope) filter(m manifest.Manifest) manifest.Manifest {
	result := manifest.Manifest{}
	for _, entry := range m {
		if s.contains(entry.Path) {
			result = append(result, entry)
		}
	}
	return result
}

func (a *Agent) loadScope(client synclist.Client) (scope, error) {
	sc := scope{client: client, slugPrefix: a.cfg.SlugPrefix}

	path := filepath.Join(mirrorDir(a.cfg), synclist.FileName)
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return sc, nil
	}
	if err != nil {
		return scope{}, domain.Error(err, "read server sync list", slog.String("path", path))
	}

	rules, err := synclist.ParseServer(data)
	if err != nil {
		return scope{}, domain.Error(err, "parse server sync list", slog.String("path", path))
	}
	sc.server = &rules
	return sc, nil
}
