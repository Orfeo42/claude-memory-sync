package syncer

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/manifest"
	"claude-memory-sync/internal/projectslug"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/syncwire"
	"claude-memory-sync/internal/usage"
	"claude-memory-sync/internal/usagescan"
)

const usageStateFile = "usage-scan.json"

const (
	legacyStagingDir = "staging"
	legacyMirrorDir  = "canonical-mirror"
)

type Agent struct {
	cfg Config
	api *apiClient
	now func() time.Time
}

func New(cfg Config) *Agent {
	return &Agent{cfg: cfg, api: newAPIClient(cfg), now: time.Now}
}

func (a *Agent) RunCycle(ctx context.Context) error {
	if err := a.removeLegacyState(ctx); err != nil {
		return err
	}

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

	client.Extracts = synclist.Extracts{}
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

	remote, err := a.api.manifest(ctx)
	if err != nil {
		return domain.Error(err, "fetch manifest")
	}

	if err := a.downSync(ctx, scanned.receive, remote, roots); err != nil {
		return domain.Error(err, "down-sync")
	}

	return errors.Join(usageErr, a.syncKnowledge(ctx, roots, remote))
}

func (a *Agent) removeLegacyState(ctx context.Context) error {
	var removed []string
	for _, name := range []string{legacyStagingDir, legacyMirrorDir} {
		path := filepath.Join(a.cfg.StateDir, name)
		_, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return domain.Error(err, "stat legacy state dir", slog.String("path", path))
		}
		if err := os.RemoveAll(path); err != nil {
			return domain.Error(err, "remove legacy state dir", slog.String("path", path))
		}
		removed = append(removed, name)
	}
	if len(removed) > 0 {
		slog.InfoContext(ctx, "removed leftovers of the old git transport", slog.String("dirs", strings.Join(removed, ",")))
	}
	return nil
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
		key, ok := projectslug.Key(slug, a.cfg.SlugPrefix)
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
	key, ok := projectslug.Key(slug, a.cfg.SlugPrefix)
	if !ok {
		return "", false
	}
	canonical := "projects/" + key + "/" + tail
	return canonical, usage.ValidPath(canonical)
}

func (a *Agent) canonicalBasePath() string {
	return filepath.Join(a.cfg.StateDir, canonicalBaseFile)
}

func attachContent(file *syncwire.File, src string) error {
	content, err := os.ReadFile(src)
	if err != nil {
		return domain.Error(err, "read local source file", slog.String("path", src))
	}
	file.Content = &content
	file.SHA256 = syncwire.Sum(content)
	return nil
}

func requestDigest(req syncwire.PushRequest) (string, error) {
	files := make([]syncwire.File, 0, len(req.Files))
	for _, file := range req.Files {
		files = append(files, syncwire.File{Path: file.Path, SHA256: file.SHA256})
	}
	req.Files = files
	data, err := json.Marshal(req)
	if err != nil {
		return "", domain.Error(err, "encode push digest")
	}
	return syncwire.Sum(data), nil
}

func buildFiles(scanned scanResult, sent sentList) ([]syncwire.File, error) {
	files := make([]syncwire.File, 0, len(scanned.send))
	for _, entry := range scanned.send {
		file := syncwire.File{Path: entry.Path, SHA256: entry.SHA256}
		if sent.files[entry.Path] != entry.SHA256 {
			if err := attachContent(&file, scanned.paths[entry.Path]); err != nil {
				return nil, err
			}
		}
		files = append(files, file)
	}
	return files, nil
}

func (a *Agent) sendPush(ctx context.Context, req syncwire.PushRequest, scanned scanResult) (syncwire.PushResponse, error) {
	resp, err := a.api.push(ctx, req)
	var missing *missingContentError
	if !errors.As(err, &missing) {
		return resp, err
	}

	for _, path := range missing.paths {
		index := slices.IndexFunc(req.Files, func(f syncwire.File) bool { return f.Path == path })
		if index < 0 {
			return syncwire.PushResponse{}, domain.Error(domain.ErrUpstream, "memory server asked for a file that was not sent", slog.String("path", path))
		}
		if err := attachContent(&req.Files[index], scanned.paths[path]); err != nil {
			return syncwire.PushResponse{}, err
		}
	}
	resp, err = a.api.push(ctx, req)
	if errors.As(err, &missing) {
		return syncwire.PushResponse{}, domain.Error(domain.ErrConflict, "memory server still lacks file content", slog.String("paths", strings.Join(missing.paths, ",")))
	}
	return resp, err
}

func (a *Agent) upSync(ctx context.Context, scanned scanResult, roots rootSet, usageContent, syncContent []byte) error {
	sentPath := filepath.Join(a.cfg.StateDir, sentPathsFile)
	sent, err := loadSentList(sentPath)
	if err != nil {
		return err
	}

	recorded, nextSent := roots.planDeletions(ctx, scanned.send, sent)
	deletionsText, err := updateDeletions(ctx, a.cfg.StateDir, scanned.send, recorded)
	if err != nil {
		return err
	}
	files, err := buildFiles(scanned, sent)
	if err != nil {
		return err
	}
	req := syncwire.PushRequest{Lists: string(syncContent), Usage: string(usageContent), Deletions: deletionsText, Files: files}

	unchanged, err := a.pushUnchanged(req, sent.known)
	if err != nil {
		return err
	}
	if unchanged {
		return nil
	}

	resp, err := a.sendPush(ctx, req, scanned)
	if err != nil {
		return domain.Error(err, "push")
	}
	return a.recordPush(ctx, req, resp, nextSent)
}

func (a *Agent) pushUnchanged(req syncwire.PushRequest, sentKnown bool) (bool, error) {
	digest, err := requestDigest(req)
	if err != nil {
		return false, err
	}
	last, err := os.ReadFile(filepath.Join(a.cfg.StateDir, pushDigestFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, domain.Error(err, "read push digest", slog.String("path", pushDigestFile))
	}
	return sentKnown && string(last) == digest, nil
}

func (a *Agent) recordPush(ctx context.Context, req syncwire.PushRequest, resp syncwire.PushResponse, nextSent map[string]string) error {
	for _, file := range req.Files {
		nextSent[file.Path] = file.SHA256
	}
	if err := saveSentFiles(filepath.Join(a.cfg.StateDir, sentPathsFile), nextSent); err != nil {
		return err
	}
	digest, err := requestDigest(req)
	if err != nil {
		return err
	}
	if err := writeStateFile(a.cfg.StateDir, pushDigestFile, []byte(digest)); err != nil {
		return err
	}
	if resp.Changed > 0 {
		slog.InfoContext(ctx, "pushed sync files", slog.Int("changed_paths", resp.Changed))
	}
	return nil
}

func wantedPaths(diff map[string]manifest.ChangeType, remoteMap map[string]manifest.Entry, roots rootSet) []string {
	var wanted []string
	for path, change := range diff {
		_, inRemote := remoteMap[path]
		if change == manifest.RemoteOnlyChange || (change == manifest.BothChanged && roots.client.Conflict == synclist.ConflictRemote && inRemote) {
			wanted = append(wanted, path)
		}
	}
	return wanted
}

func (a *Agent) downSync(ctx context.Context, receive manifest.Manifest, remote syncwire.ManifestResponse, roots rootSet) error {
	if remote.Version == "" {
		return nil
	}

	sc, err := loadScope(roots, remote.Lists)
	if err != nil {
		return err
	}

	canonicalCurrent := canonicalManifest(remote)
	canonicalBase, err := loadManifest(a.canonicalBasePath())
	if err != nil {
		return domain.Error(err, "load canonical base")
	}

	local := sc.filter(receive)
	scopedCurrent := sc.filter(canonicalCurrent)
	diff := manifest.Diff(local, sc.filter(canonicalBase), scopedCurrent)
	if remote.Processed {
		settleProcessed(diff, local, scopedCurrent, pendingSet(remote.Pending), roots)
	}

	localMap := local.Map()
	remoteMap := scopedCurrent.Map()
	contents, err := a.download(ctx, remote, wantedPaths(diff, remoteMap, roots))
	if err != nil {
		return err
	}

	for path, change := range diff {
		if err := a.applyCanonicalChange(ctx, path, change, localMap, remoteMap, contents, roots); err != nil {
			return err
		}
	}

	if err := saveManifest(a.canonicalBasePath(), canonicalCurrent); err != nil {
		return domain.Error(err, "save canonical base")
	}
	return nil
}

func pendingSet(paths []string) map[string]bool {
	pending := make(map[string]bool, len(paths))
	for _, path := range paths {
		pending[path] = true
	}
	return pending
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

func (a *Agent) applyCanonicalChange(ctx context.Context, path string, change manifest.ChangeType, localMap, remoteMap map[string]manifest.Entry, contents map[string][]byte, roots rootSet) error {
	switch change {
	case manifest.RemoteOnlyChange:
		_, err := a.applyRemoteFile(ctx, path, localMap, contents, roots)
		return err
	case manifest.RemoteDelete:
		_, err := a.applyRemoteDelete(ctx, path, localMap, roots)
		return err
	case manifest.BothChanged:
		if roots.client.Conflict != synclist.ConflictRemote {
			slog.WarnContext(ctx, "local wins, skipping canonical update", slog.String("path", path))
			return nil
		}
		return a.applyRemoteWins(ctx, path, localMap, remoteMap, contents, roots)
	default:
		return nil
	}
}

func (a *Agent) applyRemoteWins(ctx context.Context, path string, localMap, remoteMap map[string]manifest.Entry, contents map[string][]byte, roots rootSet) error {
	if _, inRemote := remoteMap[path]; inRemote {
		applied, err := a.applyRemoteFile(ctx, path, localMap, contents, roots)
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

func (a *Agent) applyRemoteFile(ctx context.Context, path string, localMap map[string]manifest.Entry, contents map[string][]byte, roots rootSet) (bool, error) {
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

	content, ok := contents[path]
	if !ok {
		return false, domain.Error(domain.ErrInternal, "downloaded content is missing", slog.String("path", path))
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
