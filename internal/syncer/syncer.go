package syncer

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/manifest"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/usage"
	"claude-memory-sync/internal/usagescan"
)

const usageStateFile = "usage-scan.json"

type Agent struct {
	cfg Config
}

func New(cfg Config) *Agent {
	return &Agent{cfg: cfg}
}

func (a *Agent) RunCycle(ctx context.Context) error {
	client, err := a.loadClientConfig(ctx)
	if err != nil {
		return err
	}

	roots, err := resolveRoots(client, a.cfg.SlugPrefix)
	if err != nil {
		return domain.Error(err, "resolve sync roots")
	}

	scanned, err := scanLocal(roots)
	if err != nil {
		return domain.Error(err, "scan local")
	}

	syncContent, err := client.Marshal()
	if err != nil {
		return domain.Error(err, "marshal sync list")
	}

	var usageContent []byte
	var usageErr error
	if claudeDir, ok := roots.claudeDir(); ok {
		usageContent, usageErr = a.scanUsage(claudeDir)
	}

	if err := a.upSync(ctx, scanned, roots, usageContent, syncContent); err != nil {
		return domain.Error(err, "up-sync")
	}

	state, err := processedState(ctx, stagingDir(a.cfg))
	if err != nil {
		return domain.Error(err, "read intake marker")
	}

	if err := a.downSync(ctx, scanned.receive, state, roots); err != nil {
		return domain.Error(err, "down-sync")
	}

	return errors.Join(usageErr, a.syncKnowledge(ctx, roots))
}

func (a *Agent) scanUsage(claudeDir string) ([]byte, error) {
	path := filepath.Join(a.cfg.StateDir, usageStateFile)
	state, err := usagescan.LoadState(path)
	if err != nil {
		return nil, domain.Error(err, "load usage state")
	}

	state, scanErr := usagescan.Scan(claudeDir, state, time.Now())
	if err := usagescan.SaveState(path, state); err != nil {
		return nil, domain.Error(err, "save usage state")
	}
	if scanErr != nil {
		return nil, domain.Error(scanErr, "scan usage logs")
	}

	return a.usageFile(state).Marshal()
}

func (a *Agent) usageFile(state usagescan.State) usage.File {
	counts := make(map[string]map[string]int, len(state.Counts))
	for path, days := range state.Counts {
		canonical, ok := a.canonicalUsagePath(path)
		if ok {
			counts[canonical] = days
		}
	}
	return usage.File{Version: usage.FormatVersion, Since: state.Since, Counts: counts, Tokens: a.canonicalTokens(state.Tokens)}
}

func (a *Agent) canonicalTokens(local map[string]map[string]usage.Tokens) map[string]map[string]usage.Tokens {
	var tokens map[string]map[string]usage.Tokens
	for slug, days := range local {
		key, ok := canonicalKey(slug, a.cfg.SlugPrefix)
		if !ok || !usage.ValidProject(key) {
			continue
		}
		if tokens == nil {
			tokens = map[string]map[string]usage.Tokens{}
		}
		if tokens[key] == nil {
			tokens[key] = map[string]usage.Tokens{}
		}
		for day, t := range days {
			tokens[key][day] = tokens[key][day].Add(t)
		}
	}
	return tokens
}

func (a *Agent) canonicalUsagePath(path string) (string, bool) {
	rest, isProject := strings.CutPrefix(path, "projects/")
	if !isProject {
		return path, usage.ValidPath(path)
	}
	slug, tail, found := strings.Cut(rest, "/")
	if !found {
		return "", false
	}
	key, ok := canonicalKey(slug, a.cfg.SlugPrefix)
	if !ok {
		return "", false
	}
	canonical := "projects/" + key + "/" + tail
	return canonical, usage.ValidPath(canonical)
}

func (a *Agent) canonicalBasePath() string {
	return filepath.Join(a.cfg.StateDir, canonicalBaseFile)
}

func (a *Agent) upSync(ctx context.Context, scanned scanResult, roots rootSet, usageContent, syncContent []byte) error {
	sentPath := filepath.Join(a.cfg.StateDir, sentPathsFile)
	sent, err := loadSentList(sentPath)
	if err != nil {
		return err
	}
	if err := ensureStagingRepo(ctx, a.cfg); err != nil {
		return err
	}
	dir := stagingDir(a.cfg)
	if err := syncWorktree(dir, scanned.send, scanned.paths); err != nil {
		return err
	}

	recorded, nextSent := roots.planDeletions(ctx, scanned.send, sent)
	if err := stageDeletions(ctx, dir, scanned.send, recorded); err != nil {
		return err
	}

	if usageContent != nil {
		usagePath := filepath.Join(dir, usage.FileName)
		if err := os.WriteFile(usagePath, usageContent, 0o600); err != nil {
			return domain.Error(err, "write staging usage file", slog.String("path", usagePath))
		}
	}
	syncPath := filepath.Join(dir, synclist.FileName)
	if err := os.WriteFile(syncPath, syncContent, 0o600); err != nil {
		return domain.Error(err, "write staging sync list", slog.String("path", syncPath))
	}
	if err := commitAndPush(ctx, dir); err != nil {
		return err
	}
	return savePathSet(sentPath, nextSent)
}

func (a *Agent) downSync(ctx context.Context, receive manifest.Manifest, state processed, roots rootSet) error {
	if err := ensureCanonicalMirror(ctx, a.cfg); err != nil {
		return err
	}

	sc, err := a.loadScope(roots)
	if err != nil {
		return err
	}

	canonicalCurrent, err := canonicalManifest(a.cfg)
	if err != nil {
		return err
	}
	canonicalBase, err := loadManifest(a.canonicalBasePath())
	if err != nil {
		return domain.Error(err, "load canonical base")
	}

	local := sc.filter(receive)
	scopedCurrent := sc.filter(canonicalCurrent)
	diff := manifest.Diff(local, sc.filter(canonicalBase), scopedCurrent)
	if state.known && canonicalMainRefExists(ctx, mirrorDir(a.cfg)) {
		settleProcessed(diff, local, scopedCurrent, state.pending, roots)
	}

	localMap := local.Map()
	remoteMap := scopedCurrent.Map()
	for path, change := range diff {
		if err := a.applyCanonicalChange(ctx, path, change, localMap, remoteMap, roots); err != nil {
			return err
		}
	}

	if err := saveManifest(a.canonicalBasePath(), canonicalCurrent); err != nil {
		return domain.Error(err, "save canonical base")
	}
	return nil
}

func settleProcessed(diff map[string]manifest.ChangeType, local, remote manifest.Manifest, pending map[string]bool, roots rootSet) {
	localMap := local.Map()
	remoteMap := remote.Map()

	for path, change := range diff {
		if change != manifest.BothChanged && change != manifest.LocalOnlyChange {
			continue
		}
		if _, inLocal := localMap[path]; !inLocal || pending[path] {
			continue
		}
		t, err := roots.target(path)
		if err != nil || !roots.client.Roots[t.root].Send.Match(t.rel) {
			continue
		}
		if _, inRemote := remoteMap[path]; inRemote {
			diff[path] = manifest.RemoteOnlyChange
			continue
		}
		diff[path] = manifest.RemoteDelete
	}
}

func localUnchanged(ctx context.Context, localMap map[string]manifest.Entry, path, target string) bool {
	entry, scanned := localMap[path]
	if !scanned {
		return true
	}

	sum, err := manifest.HashFile(target)
	if err == nil && sum == entry.SHA256 {
		return true
	}

	slog.WarnContext(ctx, "local file changed during cycle, skipping canonical update", slog.String("path", path))
	return false
}

func (a *Agent) applyCanonicalChange(ctx context.Context, path string, change manifest.ChangeType, localMap, remoteMap map[string]manifest.Entry, roots rootSet) error {
	switch change {
	case manifest.RemoteOnlyChange:
		_, err := a.applyRemoteFile(ctx, path, localMap, roots)
		return err
	case manifest.RemoteDelete:
		_, err := a.applyRemoteDelete(ctx, path, localMap, roots)
		return err
	case manifest.BothChanged:
		if roots.client.Conflict != synclist.ConflictRemote {
			slog.WarnContext(ctx, "local wins, skipping canonical update", slog.String("path", path))
			return nil
		}
		return a.applyRemoteWins(ctx, path, localMap, remoteMap, roots)
	default:
		return nil
	}
}

func (a *Agent) applyRemoteWins(ctx context.Context, path string, localMap, remoteMap map[string]manifest.Entry, roots rootSet) error {
	if _, inRemote := remoteMap[path]; inRemote {
		applied, err := a.applyRemoteFile(ctx, path, localMap, roots)
		if err != nil {
			return err
		}
		if applied {
			slog.InfoContext(ctx, "remote wins, replaced local file", slog.String("path", path))
		}
		return nil
	}
	applied, err := a.applyRemoteDelete(ctx, path, localMap, roots)
	if err != nil {
		return err
	}
	if applied {
		slog.InfoContext(ctx, "remote wins, deleted local file", slog.String("path", path))
	}
	return nil
}

func (a *Agent) applyRemoteFile(ctx context.Context, path string, localMap map[string]manifest.Entry, roots rootSet) (bool, error) {
	t, err := roots.target(path)
	if err != nil {
		slog.WarnContext(ctx, "skipping canonical file with unmappable path",
			slog.String("path", path),
			slog.String("error", err.Error()),
		)
		return false, nil
	}
	local := filepath.Join(t.dir, filepath.FromSlash(t.rel))

	if !localUnchanged(ctx, localMap, path, local) {
		return false, nil
	}

	content, err := os.ReadFile(filepath.Join(mirrorDir(a.cfg), filepath.FromSlash(path)))
	if err != nil {
		return false, domain.Error(err, "read canonical mirror file", slog.String("path", path))
	}

	if err := writeUnderRoot(t.dir, t.rel, content); err != nil {
		return false, err
	}

	slog.InfoContext(ctx, "down-synced changed file", slog.String("path", path))
	return true, nil
}

func writeUnderRoot(dir, rel string, content []byte) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return domain.Error(err, "open sync root dir", slog.String("path", dir))
	}
	defer root.Close()

	if parent := filepath.Dir(filepath.FromSlash(rel)); parent != "." {
		if err := root.MkdirAll(parent, 0o750); err != nil {
			return domain.Error(err, "create parent dir", slog.String("path", parent))
		}
	}
	if err := root.WriteFile(filepath.FromSlash(rel), content, 0o600); err != nil {
		return domain.Error(err, "write local file", slog.String("path", rel))
	}
	return nil
}

func (a *Agent) applyRemoteDelete(ctx context.Context, path string, localMap map[string]manifest.Entry, roots rootSet) (bool, error) {
	t, err := roots.target(path)
	if err != nil {
		slog.WarnContext(ctx, "skipping canonical delete with unmappable path",
			slog.String("path", path),
			slog.String("error", err.Error()),
		)
		return false, nil
	}
	local := filepath.Join(t.dir, filepath.FromSlash(t.rel))

	if !localUnchanged(ctx, localMap, path, local) {
		return false, nil
	}

	if err := removeUnderRoot(t.dir, t.rel); err != nil {
		return false, err
	}

	slog.InfoContext(ctx, "down-synced deleted file", slog.String("path", path))
	return true, nil
}

func removeUnderRoot(dir, rel string) error {
	root, err := os.OpenRoot(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return domain.Error(err, "open sync root dir", slog.String("path", dir))
	}
	defer root.Close()

	if err := root.Remove(filepath.FromSlash(rel)); err != nil && !os.IsNotExist(err) {
		return domain.Error(err, "delete local file", slog.String("path", rel))
	}
	return nil
}
