package syncer

import (
	"errors"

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

func loadScope(roots rootSet, lists string) (scope, error) {
	sc := scope{roots: roots}
	if lists == "" {
		return sc, nil
	}

	rules, err := synclist.ParseServer([]byte(lists))
	if err != nil {
		return scope{}, domain.Error(err, "parse server sync list")
	}
	sc.server = &rules
	return sc, nil
}
