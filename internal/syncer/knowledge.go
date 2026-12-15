package syncer

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"regexp"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/machinelayout"
	"claude-memory-sync/internal/syncwire"
)

const knowledgeDir = "knowledge"

//go:embed knowledge_protocol.md
var knowledgeProtocol []byte

var noteLink = regexp.MustCompile(`\[\[(` + regexp.QuoteMeta(machinelayout.ProjectsDir()) + `/[^\]\n]+)\]\]`)

func (a *Agent) syncKnowledge(ctx context.Context, roots rootSet, remote syncwire.ManifestResponse) error {
	claudeDir, ok := roots.claudeDir()
	if !ok {
		return nil
	}
	if !a.cfg.KnowledgeMirror {
		return a.removeKnowledge(ctx, claudeDir)
	}

	paths, hasIndex := topicPaths(remote)
	if !hasIndex {
		return nil
	}

	contents, err := a.download(ctx, remote, paths)
	if err != nil {
		return err
	}
	desired := a.desiredKnowledge(claudeDir, contents)

	claudeRoot, err := os.OpenRoot(claudeDir)
	if err != nil {
		return domain.Error(err, "open claude dir root", slog.String("path", claudeDir))
	}
	defer claudeRoot.Close()

	root, err := openKnowledgeRoot(claudeRoot)
	if err != nil {
		return err
	}
	defer root.Close()

	if err := pruneKnowledge(root, desired); err != nil {
		return err
	}
	return writeKnowledge(root, desired)
}

func topicPaths(remote syncwire.ManifestResponse) ([]string, bool) {
	var paths []string
	hasIndex := false
	for _, entry := range remote.Files {
		isIndex := machinelayout.IsTopicsIndex(entry.Path)
		if !isIndex && !machinelayout.IsTopicPage(entry.Path) {
			continue
		}
		hasIndex = hasIndex || isIndex
		paths = append(paths, entry.Path)
	}
	return paths, hasIndex
}

func (a *Agent) removeKnowledge(ctx context.Context, claudeDir string) error {
	claudeRoot, err := os.OpenRoot(claudeDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return domain.Error(err, "open claude dir root", slog.String("path", claudeDir))
	}
	defer claudeRoot.Close()

	made, err := agentMadeKnowledge(claudeRoot)
	if err != nil || !made {
		return err
	}
	if err := claudeRoot.RemoveAll(knowledgeDir); err != nil {
		return domain.Error(err, "remove knowledge folder", slog.String("path", knowledgeDir))
	}
	slog.InfoContext(ctx, "removed knowledge folder", slog.String("path", knowledgeDir))
	return nil
}

func agentMadeKnowledge(claudeRoot *os.Root) (bool, error) {
	info, err := claudeRoot.Lstat(knowledgeDir)
	if os.IsNotExist(err) || (err == nil && !info.IsDir()) {
		return false, nil
	}
	if err != nil {
		return false, domain.Error(err, "stat knowledge root", slog.String("path", knowledgeDir))
	}

	root, err := claudeRoot.OpenRoot(knowledgeDir)
	if err != nil {
		return false, domain.Error(err, "open knowledge root", slog.String("path", knowledgeDir))
	}
	defer root.Close()

	protocolInfo, err := root.Lstat("PROTOCOL.md")
	if err != nil || !protocolInfo.Mode().IsRegular() {
		return false, nil
	}
	protocol, err := root.ReadFile("PROTOCOL.md")
	return err == nil && bytes.Equal(protocol, knowledgeProtocol), nil
}

func (a *Agent) desiredKnowledge(claudeDir string, contents map[string][]byte) map[string][]byte {
	desired := map[string][]byte{
		"PROTOCOL.md":                          knowledgeProtocol,
		path.Base(machinelayout.TopicsIndex()): contents[machinelayout.TopicsIndex()],
	}
	for path, page := range contents {
		if path != machinelayout.TopicsIndex() {
			desired[path] = a.rewriteNoteLinks(page, claudeDir)
		}
	}
	return desired
}

func (a *Agent) rewriteNoteLinks(page []byte, claudeDir string) []byte {
	return noteLink.ReplaceAllFunc(page, func(link []byte) []byte {
		local, err := localPath(string(link[2:len(link)-2]), claudeDir, a.cfg.SlugPrefix)
		if err != nil {
			return link
		}
		return []byte(local)
	})
}

func openKnowledgeRoot(claudeRoot *os.Root) (*os.Root, error) {
	info, err := claudeRoot.Lstat(knowledgeDir)
	if err == nil && !info.IsDir() {
		if err := claudeRoot.Remove(knowledgeDir); err != nil {
			return nil, domain.Error(err, "remove non-directory knowledge root", slog.String("path", knowledgeDir))
		}
	}
	if err != nil && !os.IsNotExist(err) {
		return nil, domain.Error(err, "stat knowledge root", slog.String("path", knowledgeDir))
	}
	if err := claudeRoot.MkdirAll(knowledgeDir, 0o755); err != nil {
		return nil, domain.Error(err, "create knowledge root", slog.String("path", knowledgeDir))
	}
	root, err := claudeRoot.OpenRoot(knowledgeDir)
	if err != nil {
		return nil, domain.Error(err, "open knowledge root", slog.String("path", knowledgeDir))
	}
	return root, nil
}

func pruneKnowledge(root *os.Root, desired map[string][]byte) error {
	keptDirs := map[string]bool{".": true, machinelayout.TopicsDir(): len(desired) > 2}
	var stale []string
	err := fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		_, wanted := desired[rel]
		if (d.IsDir() && keptDirs[rel]) || (d.Type().IsRegular() && wanted) {
			return nil
		}
		stale = append(stale, rel)
		if d.IsDir() {
			return fs.SkipDir
		}
		return nil
	})
	if err != nil {
		return domain.Error(err, "scan knowledge folder")
	}
	for _, rel := range stale {
		if err := root.RemoveAll(rel); err != nil {
			return domain.Error(err, "remove stale knowledge entry", slog.String("path", rel))
		}
	}
	return nil
}

func writeKnowledge(root *os.Root, desired map[string][]byte) error {
	for rel, content := range desired {
		if existing, err := root.ReadFile(rel); err == nil && bytes.Equal(existing, content) {
			continue
		}
		if err := replaceFile(root, rel, content); err != nil {
			return err
		}
	}
	return nil
}

func replaceFile(root *os.Root, rel string, content []byte) error {
	if dir := path.Dir(rel); dir != "." {
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return domain.Error(err, "create knowledge dir", slog.String("path", dir))
		}
	}
	tmp := rel + ".tmp"
	if err := root.Remove(tmp); err != nil && !os.IsNotExist(err) {
		return domain.Error(err, "remove knowledge temp file", slog.String("path", tmp))
	}
	file, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return domain.Error(err, "create knowledge temp file", slog.String("path", tmp))
	}
	_, writeErr := file.Write(content)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		_ = root.Remove(tmp)
		return domain.Error(errors.Join(writeErr, closeErr), "write knowledge temp file", slog.String("path", tmp))
	}
	if err := root.Rename(tmp, rel); err != nil {
		_ = root.Remove(tmp)
		return domain.Error(err, "replace knowledge file", slog.String("path", rel))
	}
	return nil
}
