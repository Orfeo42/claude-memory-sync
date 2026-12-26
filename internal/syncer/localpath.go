package syncer

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"claude-memory-sync/internal/projectslug"
)

const (
	globalPrefix   = "global/"
	projectsPrefix = "projects/"
)

func namespacePath(rel, slugPrefix string) (string, bool) {
	rest, isProject := strings.CutPrefix(rel, projectsPrefix)
	if !isProject {
		return globalPrefix + rel, true
	}

	slug, tail, found := strings.Cut(rest, "/")
	if !found || tail == "" {
		return globalPrefix + rel, true
	}

	key, ok := projectslug.Key(slug, slugPrefix)
	if !ok {
		return "", false
	}
	return projectsPrefix + key + "/" + tail, true
}

func localRel(nsPath, slugPrefix string) (string, error) {
	if rel, isGlobal := strings.CutPrefix(nsPath, globalPrefix); isGlobal {
		if !fs.ValidPath(rel) {
			return "", fmt.Errorf("%w: %s", errInvalidNamespacePath, nsPath)
		}
		return rel, nil
	}

	rest, isProject := strings.CutPrefix(nsPath, projectsPrefix)
	if !isProject {
		return "", fmt.Errorf("%w: %s", errInvalidNamespacePath, nsPath)
	}

	key, tail, found := strings.Cut(rest, "/")
	if !found || !fs.ValidPath(tail) {
		return "", fmt.Errorf("%w: %s", errInvalidNamespacePath, nsPath)
	}

	slug, ok := projectslug.Slug(key, slugPrefix)
	if !ok {
		return "", fmt.Errorf("%w: %s", errUnknownCanonicalKey, key)
	}
	return projectsPrefix + slug + "/" + tail, nil
}

func localPath(nsPath, claudeDir, slugPrefix string) (string, error) {
	rel, err := localRel(nsPath, slugPrefix)
	if err != nil {
		return "", err
	}
	return filepath.Join(claudeDir, filepath.FromSlash(rel)), nil
}
