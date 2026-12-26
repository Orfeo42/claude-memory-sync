package syncer

import (
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/synclist"
)

const (
	homeToken   = "~"
	homePrefix  = "~/"
	rootsPrefix = "roots/"
)

type rootSet struct {
	client     synclist.Client
	paths      map[string]string
	slugPrefix string
}

type target struct {
	root string
	dir  string
	rel  string
}

func ResolveRootPath(name, rootPath string) (string, error) {
	expanded := rootPath
	if rootPath == homeToken || strings.HasPrefix(rootPath, homePrefix) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", domain.Error(err, "resolve home dir", slog.String("root", name))
		}
		expanded = filepath.Join(home, strings.TrimPrefix(rootPath, homeToken))
	}
	if !filepath.IsAbs(expanded) {
		return "", domain.Error(domain.ErrValidation, "sync root path must be absolute", slog.String("root", name))
	}
	return filepath.Clean(expanded), nil
}

func resolveRoots(client synclist.Client, slugPrefix string) (rootSet, error) {
	paths := make(map[string]string, len(client.Roots))
	for _, name := range client.RootNames() {
		resolved, err := ResolveRootPath(name, client.Roots[name].Path)
		if err != nil {
			return rootSet{}, err
		}
		paths[name] = resolved
	}
	return rootSet{client: client, paths: paths, slugPrefix: slugPrefix}, nil
}

func (r rootSet) claudeDir() (string, bool) {
	for _, name := range r.client.RootNames() {
		if r.client.Roots[name].Kind == synclist.KindClaude {
			return r.paths[name], true
		}
	}
	return "", false
}

func (r rootSet) target(nsPath string) (target, error) {
	location, ok := r.client.Locate(nsPath)
	if !ok {
		if _, hasClaude := r.claudeDir(); strings.HasPrefix(nsPath, rootsPrefix) || !hasClaude {
			return target{}, errNoLocalRoot
		}
		return target{}, fmt.Errorf("%w: %s", errInvalidNamespacePath, nsPath)
	}

	dir := r.paths[location.Root]
	if r.client.Roots[location.Root].Kind == synclist.KindClaude {
		rel, err := localRel(nsPath, r.slugPrefix)
		if err != nil {
			return target{}, err
		}
		return target{root: location.Root, dir: dir, rel: rel}, nil
	}

	if !fs.ValidPath(location.Path) {
		return target{}, fmt.Errorf("%w: %s", errInvalidNamespacePath, nsPath)
	}
	return target{root: location.Root, dir: dir, rel: location.Path}, nil
}
