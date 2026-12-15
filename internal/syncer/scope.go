package syncer

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/manifest"
	"claude-memory-sync/internal/synclist"
)

type scope struct {
	roots  rootSet
	server *synclist.Rules
}

func (s scope) contains(nsPath string) bool {
	t, err := s.roots.target(nsPath)
	if errors.Is(err, errNoLocalRoot) {
		return false
	}
	if err != nil {
		return true
	}
	if s.server != nil && !s.server.Match(nsPath) {
		return false
	}
	return s.roots.client.Roots[t.root].Receive.Match(t.rel)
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

func (a *Agent) loadScope(roots rootSet) (scope, error) {
	sc := scope{roots: roots}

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
