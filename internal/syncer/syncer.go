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

	scanned, err := scanLocal(a.cfg.ClaudeDir, a.cfg.SlugPrefix, client)
	if err != nil {
		return domain.Error(err, "scan local")
	}

	syncContent, err := client.Marshal()
	if err != nil {
		return domain.Error(err, "marshal sync list")
	}

	usageContent, usageErr := a.scanUsage()

	if err := a.upSync(ctx, scanned, usageContent, syncContent); err != nil {
		return domain.Error(err, "up-sync")
	}

	state, err := processedState(ctx, stagingDir(a.cfg))
	if err != nil {
		return domain.Error(err, "read intake marker")
	}

	if err := a.downSync(ctx, scanned.receive, state, client); err != nil {
		return domain.Error(err, "down-sync")
	}

	return errors.Join(usageErr, a.syncKnowledge(ctx))
}

func (a *Agent) scanUsage() ([]byte, error) {
	path := filepath.Join(a.cfg.StateDir, usageStateFile)
	state, err := usagescan.LoadState(path)
	if err != nil {
		return nil, domain.Error(err, "load usage state")
	}

	state, scanErr := usagescan.Scan(a.cfg.ClaudeDir, state, time.Now())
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

func (a *Agent) upSync(ctx context.Context, scanned scanResult, usageContent, syncContent []byte) error {
	if err := ensureStagingRepo(ctx, a.cfg); err != nil {
		return err
	}
	if err := syncWorktree(stagingDir(a.cfg), scanned.send, scanned.paths); err != nil {
		return err
	}
	if usageContent != nil {
		usagePath := filepath.Join(stagingDir(a.cfg), usage.FileName)
		if err := os.WriteFile(usagePath, usageContent, 0o600); err != nil {
			return domain.Error(err, "write staging usage file", slog.String("path", usagePath))
		}
	}
	syncPath := filepath.Join(stagingDir(a.cfg), synclist.FileName)
	if err := os.WriteFile(syncPath, syncContent, 0o600); err != nil {
		return domain.Error(err, "write staging sync list", slog.String("path", syncPath))
	}
	return commitAndPush(ctx, stagingDir(a.cfg))
}

func (a *Agent) downSync(ctx context.Context, receive manifest.Manifest, state processed, client synclist.Client) error {
	if err := ensureCanonicalMirror(ctx, a.cfg); err != nil {
		return err
	}

	sc, err := a.loadScope(client)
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
		settleProcessed(diff, local, scopedCurrent, state.pending, client.Send, a.cfg.SlugPrefix)
	}

	localMap := local.Map()
	remoteMap := scopedCurrent.Map()
	for path, change := range diff {
		if err := a.applyCanonicalChange(ctx, path, change, localMap, remoteMap, client.Conflict); err != nil {
			return err
		}
	}

	if err := saveManifest(a.canonicalBasePath(), canonicalCurrent); err != nil {
		return domain.Error(err, "save canonical base")
	}
	return nil
}

func settleProcessed(diff map[string]manifest.ChangeType, local, remote manifest.Manifest, pending map[string]bool, send synclist.Rules, slugPrefix string) {
	localMap := local.Map()
	remoteMap := remote.Map()

	for path, change := range diff {
		if change != manifest.BothChanged && change != manifest.LocalOnlyChange {
			continue
		}
		if _, inLocal := localMap[path]; !inLocal || pending[path] {
			continue
		}
		rel, err := localRel(path, slugPrefix)
		if err != nil || !send.Match(rel) {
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

func (a *Agent) applyCanonicalChange(ctx context.Context, path string, change manifest.ChangeType, localMap, remoteMap map[string]manifest.Entry, conflict synclist.Conflict) error {
	switch change {
	case manifest.RemoteOnlyChange:
		return a.applyRemoteFile(ctx, path, localMap)
	case manifest.RemoteDelete:
		return a.applyRemoteDelete(ctx, path, localMap)
	case manifest.BothChanged:
		if conflict != synclist.ConflictRemote {
			slog.WarnContext(ctx, "local wins, skipping canonical update", slog.String("path", path))
			return nil
		}
		if _, inRemote := remoteMap[path]; inRemote {
			if err := a.applyRemoteFile(ctx, path, localMap); err != nil {
				return err
			}
			slog.InfoContext(ctx, "remote wins, replaced local file", slog.String("path", path))
			return nil
		}
		if err := a.applyRemoteDelete(ctx, path, localMap); err != nil {
			return err
		}
		slog.InfoContext(ctx, "remote wins, deleted local file", slog.String("path", path))
		return nil
	default:
		return nil
	}
}

func (a *Agent) applyRemoteFile(ctx context.Context, path string, localMap map[string]manifest.Entry) error {
	target, err := localPath(path, a.cfg.ClaudeDir, a.cfg.SlugPrefix)
	if err != nil {
		slog.WarnContext(ctx, "skipping canonical file with unmappable path",
			slog.String("path", path),
			slog.String("error", err.Error()),
		)
		return nil
	}

	if !localUnchanged(ctx, localMap, path, target) {
		return nil
	}

	content, err := os.ReadFile(filepath.Join(mirrorDir(a.cfg), filepath.FromSlash(path)))
	if err != nil {
		return domain.Error(err, "read canonical mirror file", slog.String("path", path))
	}

	if err := writeUnderClaudeDir(a.cfg.ClaudeDir, target, content); err != nil {
		return err
	}

	slog.InfoContext(ctx, "down-synced changed file", slog.String("path", path))
	return nil
}

func writeUnderClaudeDir(claudeDir, target string, content []byte) error {
	rel, err := filepath.Rel(claudeDir, target)
	if err != nil {
		return domain.Error(err, "compute relative claude dir path", slog.String("path", target))
	}

	root, err := os.OpenRoot(claudeDir)
	if err != nil {
		return domain.Error(err, "open claude dir root", slog.String("path", claudeDir))
	}
	defer root.Close()

	if parent := filepath.Dir(rel); parent != "." {
		if err := root.MkdirAll(parent, 0o750); err != nil {
			return domain.Error(err, "create parent dir", slog.String("path", parent))
		}
	}
	if err := root.WriteFile(rel, content, 0o600); err != nil {
		return domain.Error(err, "write local file", slog.String("path", rel))
	}
	return nil
}

func (a *Agent) applyRemoteDelete(ctx context.Context, path string, localMap map[string]manifest.Entry) error {
	target, err := localPath(path, a.cfg.ClaudeDir, a.cfg.SlugPrefix)
	if err != nil {
		slog.WarnContext(ctx, "skipping canonical delete with unmappable path",
			slog.String("path", path),
			slog.String("error", err.Error()),
		)
		return nil
	}

	if !localUnchanged(ctx, localMap, path, target) {
		return nil
	}

	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		return domain.Error(err, "delete local file", slog.String("path", target))
	}

	slog.InfoContext(ctx, "down-synced deleted file", slog.String("path", path))
	return nil
}
