package flows

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/corpus"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/dream"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/intake"
	"claude-memory-sync/internal/knowgraph"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/workrepo"
)

const (
	dreamPlanPrompt     = "dream-plan"
	dreamFidelityPrompt = "dream-fidelity"
	dreamDateLayout     = "2006-01-02"
	dreamFenceOpen      = "```json"
	dreamFenceClose     = "```"
)

const errDreamJudgeFormat = flowError("dream judge answer is not the expected JSON object")

type dreamScope struct {
	first   bool
	head    string
	marker  string
	all     []string
	planned map[string]bool
	unused  map[string][]string
	visit   []string
	unusedN int
}

type dreamReplayReport struct {
	First    bool     `json:"first"`
	Head     string   `json:"head"`
	Marker   string   `json:"marker"`
	Projects []string `json:"projects"`
	Unused   int      `json:"unused"`
}

type dreamBlocked struct {
	File string `json:"file"`
	Why  string `json:"why"`
}

type dreamVerdict struct {
	Blocked []dreamBlocked `json:"blocked"`
}

type dreamResult struct {
	Applied  []dream.Applied  `json:"applied"`
	Rejected []dream.Rejected `json:"rejected"`
	Blocked  []dreamBlocked   `json:"blocked"`
}

type dreamJudged struct {
	kept    []dream.Change
	blocked []dreamBlocked
}

type dreamCommitted struct {
	applied dream.Applied
	sha     string
}

func (r *Runner) dream(ctx context.Context, x *run) error {
	err := x.step(ctx, "ensure_work", func(ctx context.Context) (string, error) {
		return "", gitutil.WithFileLock(r.cfg.Lock, func() error {
			return workrepo.EnsureWork(ctx, r.cfg.ReposDir, r.cfg.WorkDir)
		})
	})
	if err != nil {
		return err
	}

	var scope dreamScope
	err = x.step(ctx, "replay", func(ctx context.Context) (string, error) {
		computed, err := r.dreamReplay(ctx)
		if err != nil {
			return "", err
		}
		scope = computed
		out, err := json.Marshal(dreamReplayReport{First: scope.first, Head: scope.head, Marker: scope.marker, Projects: scope.visit, Unused: scope.unusedN})
		if err != nil {
			return "", domain.Error(err, "encode dream replay failed")
		}
		return string(out), nil
	})
	if err != nil {
		return err
	}
	x.count("projects", len(scope.visit))

	if err := r.dreamIndexStub(ctx, x); err != nil {
		return err
	}

	if err := r.dreamProjects(ctx, x, scope); err != nil {
		return err
	}
	failed, err := r.dreamTopics(ctx, x, scope)
	if err != nil {
		return err
	}

	err = x.step(ctx, "push", func(ctx context.Context) (string, error) {
		return "", workrepo.Push(ctx, r.cfg.WorkDir, r.cfg.Lock)
	})
	if err != nil {
		return err
	}

	return r.dreamAdvanceMarkers(ctx, x, scope.head, failed)
}

func (r *Runner) dreamIndexStub(ctx context.Context, x *run) error {
	var sha string
	var paths []string
	err := x.step(ctx, "index_stub", func(ctx context.Context) (string, error) {
		err := gitutil.WithFileLock(r.cfg.Lock, func() error {
			var err error
			paths, err = dream.StubIndexes(r.cfg.WorkDir)
			if err == nil && len(paths) > 0 {
				sha, err = workrepo.CommitPaths(ctx, r.cfg.WorkDir, "dream: index replaced by stub", paths)
			}
			if err == nil {
				return nil
			}
			return r.dreamAbort(ctx, err)
		})
		if err != nil {
			return "", err
		}
		return "", r.dreamRecordIndexStub(ctx, x, sha, paths)
	})
	if err != nil {
		return err
	}
	x.count("index_stubbed", len(paths))
	return nil
}

func (r *Runner) dreamRecordIndexStub(ctx context.Context, x *run, sha string, paths []string) error {
	if sha == "" {
		return nil
	}
	return r.dreamRecord(ctx, x, client.CreateChangeRequest{
		Kind:      changes.KindRewritten,
		Reason:    "index replaced by stub",
		Summary:   fmt.Sprintf("%d MEMORY.md files replaced by the stub", len(paths)),
		Paths:     paths,
		CommitSHA: sha,
	})
}

func (r *Runner) dreamAdvanceMarkers(ctx context.Context, x *run, head string, failed dreamTopicsFailed) error {
	if x.failed > failed.facts+failed.rules {
		err := x.mark(ctx, "advance_marker", "a project failed; the same changes are looked at again next run")
		if err != nil {
			return err
		}
	} else {
		err := x.step(ctx, "advance_marker", func(ctx context.Context) (string, error) {
			return "", dream.AdvanceMarker(ctx, r.cfg.ReposDir, head)
		})
		if err != nil {
			return err
		}
	}

	if err := r.dreamAdvanceFactsMarker(ctx, x, head, failed); err != nil {
		return err
	}

	if failed.rulesHold {
		return x.mark(ctx, "advance_rules_marker", "the rules scan or the retry list failed; the same notes are looked at again next run")
	}
	return x.step(ctx, "advance_rules_marker", func(ctx context.Context) (string, error) {
		return "", dream.AdvanceRulesMarker(ctx, r.cfg.ReposDir, head)
	})
}

func (r *Runner) dreamAdvanceFactsMarker(ctx context.Context, x *run, head string, failed dreamTopicsFailed) error {
	switch {
	case failed.factsOff:
		return x.mark(ctx, "advance_facts_marker", "knowledge pages are off; the notes are read when they are turned on again")
	case failed.facts > 0:
		return x.mark(ctx, "advance_facts_marker", "a facts step failed; the same notes are looked at again next run")
	}
	return x.step(ctx, "advance_facts_marker", func(ctx context.Context) (string, error) {
		return "", dream.AdvanceFactsMarker(ctx, r.cfg.ReposDir, head)
	})
}

func (r *Runner) dreamProjects(ctx context.Context, x *run, scope dreamScope) error {
	for _, key := range scope.visit {
		if err := r.dreamProject(ctx, x, scope, key); err != nil {
			if ctx.Err() != nil {
				return domain.Error(ctx.Err(), "dream cancelled")
			}
			continue
		}
	}
	return nil
}

func (r *Runner) dreamReplay(ctx context.Context) (dreamScope, error) {
	head, err := workrepo.Head(ctx, r.cfg.WorkDir)
	if err != nil {
		return dreamScope{}, err
	}
	marker, err := dream.Marker(ctx, r.cfg.ReposDir)
	if err != nil {
		return dreamScope{}, err
	}
	projects, err := corpus.ListProjects(ctx, r.cfg.WorkDir)
	if err != nil {
		return dreamScope{}, err
	}

	all := make([]string, 0, len(projects))
	for _, p := range projects {
		all = append(all, p.Key)
	}
	sort.Strings(all)

	planned, err := r.dreamPlanned(ctx, marker, head, projects, all)
	if err != nil {
		return dreamScope{}, err
	}
	candidates, err := r.deps.Graph.ForgetCandidates(ctx)
	if err != nil {
		return dreamScope{}, domain.WrapError(err, slog.String("operation", "forget_candidates"))
	}

	scope := dreamScope{first: marker == "", head: head, marker: marker, all: all, planned: map[string]bool{}, unused: map[string][]string{}, unusedN: len(candidates)}
	visit := map[string]bool{}
	for _, key := range planned {
		scope.planned[key] = true
		visit[key] = true
	}
	for _, node := range candidates {
		scope.unused[node.Project] = append(scope.unused[node.Project], layout.Classify(node.ID).File)
		visit[node.Project] = true
	}
	scope.visit = slices.Sorted(maps.Keys(visit))
	if scope.visit == nil {
		scope.visit = []string{}
	}
	return scope, nil
}

func synthKeysInRange(projects []corpus.ProjectSummary, minEntries, maxEntries int) []string {
	keys := make([]string, 0, len(projects))
	for _, p := range projects {
		if p.Entries >= minEntries && p.Entries < maxEntries {
			keys = append(keys, p.Key)
		}
	}
	sort.Strings(keys)
	return keys
}

func (r *Runner) dreamPlanned(ctx context.Context, marker, head string, projects []corpus.ProjectSummary, all []string) ([]string, error) {
	if marker == "" {
		return synthKeysInRange(projects, 1, math.MaxInt), nil
	}
	changed, err := workrepo.ChangedPaths(ctx, r.cfg.WorkDir, marker, head)
	if err != nil {
		return nil, err
	}
	graph, err := r.deps.Graph.View(ctx, knowgraph.Filter{})
	if err != nil {
		return nil, domain.WrapError(err, slog.String("operation", "graph_view"))
	}
	scoped, err := dream.Scope(r.cfg.WorkDir, changed, graph)
	if err != nil {
		return nil, err
	}
	namesakes, err := dream.NamesakeProjects(r.cfg.WorkDir, all)
	if err != nil {
		return nil, err
	}
	return slices.Compact(slices.Sorted(slices.Values(slices.Concat(scoped, namesakes)))), nil
}

func (r *Runner) dreamProject(ctx context.Context, x *run, scope dreamScope, key string) error {
	entries, err := dream.ReadEntries(r.cfg.WorkDir, key)
	if err != nil {
		return x.step(ctx, "dream:"+key, func(context.Context) (string, error) { return "", err })
	}
	if len(entries) == 0 {
		return nil
	}
	return x.step(ctx, "dream:"+key, func(ctx context.Context) (string, error) {
		return r.dreamProjectRun(ctx, x, scope, key, entries)
	})
}

func (r *Runner) dreamProjectRun(ctx context.Context, x *run, scope dreamScope, key string, entries map[string]string) (string, error) {
	planned, err := r.dreamPlan(ctx, x, scope, key)
	if err != nil {
		return "", err
	}
	changes := slices.Concat(planned, dreamUnusedChanges(scope.unused[key], planned))

	valid, rejected := dream.Validate(changes, dream.Facts{WorkDir: r.cfg.WorkDir, Project: key, Entries: entries, Projects: scope.all})
	x.count("rejected", len(rejected))

	judged, err := r.dreamJudge(ctx, x, scope, key, valid)
	if err != nil {
		return "", err
	}
	x.count("blocked", len(judged.blocked))

	if err := r.dreamArchiveStop(ctx, x, scope.first, key, judged.kept, len(entries)); err != nil {
		return "", err
	}

	applied, err := r.dreamApplyAll(ctx, x, key, judged.kept)
	if err != nil {
		return "", err
	}

	result := dreamResult{Applied: applied, Rejected: rejected, Blocked: judged.blocked}
	if result.Rejected == nil {
		result.Rejected = []dream.Rejected{}
	}
	out, err := json.Marshal(result)
	if err != nil {
		return "", domain.Error(err, "encode dream result failed", slog.String("project", key))
	}
	return string(out), nil
}

func (r *Runner) dreamPlan(ctx context.Context, x *run, scope dreamScope, key string) ([]dream.Change, error) {
	if !scope.planned[key] {
		return nil, nil
	}

	rules, err := dream.RulesCiting(r.cfg.WorkDir, key)
	if err != nil {
		return nil, err
	}
	namesakes, err := dream.Namesakes(r.cfg.WorkDir, key, scope.all)
	if err != nil {
		return nil, err
	}
	var input bytes.Buffer
	input.WriteString("TODAY: " + time.Now().UTC().Format(dreamDateLayout) + "\nPROJECT: " + key + "\nOTHER PROJECTS:\n")
	for _, other := range scope.all {
		if other != key {
			input.WriteString(other + "\n")
		}
	}
	input.WriteString("RULES CITING THIS PROJECT:\n" + rules + "\nSAME NAME IN OTHER PROJECTS:\n" + namesakes + "\n")
	if err := corpus.WriteContext(ctx, &input, r.cfg.ReposDir, r.cfg.WorkDir, key, intake.ScanResult{}); err != nil {
		return nil, err
	}

	text, err := x.ask(ctx, dreamPlanPrompt, ParamSynthModel, input.String())
	if err != nil {
		return nil, err
	}
	plan, err := dream.Parse(strings.NewReader(text))
	if err != nil {
		return nil, domain.Error(err, "parse dream plan failed", slog.String("project", key))
	}
	return plan.Changes, nil
}

func dreamUnusedChanges(files []string, planned []dream.Change) []dream.Change {
	taken := map[string]bool{}
	for _, change := range planned {
		taken[change.File] = true
		for _, from := range change.From {
			taken[from] = true
		}
	}

	var out []dream.Change
	for _, file := range files {
		if !taken[file] {
			out = append(out, dream.Change{Kind: dream.KindArchive, File: file, Reason: archive.ReasonUnused})
		}
	}
	return out
}

func dreamJudgeable(change dream.Change) bool {
	if change.Kind == dream.KindMove {
		return false
	}
	return change.Kind != dream.KindArchive || change.Reason != archive.ReasonUnused
}

func (r *Runner) dreamJudge(ctx context.Context, x *run, scope dreamScope, key string, valid []dream.Change) (dreamJudged, error) {
	judgeable := slices.DeleteFunc(slices.Clone(valid), func(change dream.Change) bool { return !dreamJudgeable(change) })
	if len(judgeable) == 0 {
		return dreamJudged{kept: valid, blocked: []dreamBlocked{}}, nil
	}

	rules, err := dream.RulesCiting(r.cfg.WorkDir, key)
	if err != nil {
		return dreamJudged{}, err
	}
	namesakes, err := dream.Namesakes(r.cfg.WorkDir, key, scope.all)
	if err != nil {
		return dreamJudged{}, err
	}
	before, err := dreamReadEntries(filepath.Join(r.cfg.WorkDir, filepath.FromSlash(layout.NotesDir(key))))
	if err != nil {
		return dreamJudged{}, err
	}
	input := "TODAY: " + time.Now().UTC().Format(dreamDateLayout) + "\nRULES CITING THIS PROJECT:\n" + rules + "\nSAME NAME IN OTHER PROJECTS:\n" + namesakes + "\n=== BEFORE ===\n" + before + "=== CHANGES ===\n" + dream.Format(judgeable)

	answer, err := x.ask(ctx, dreamFidelityPrompt, ParamFidelityModel, input)
	if err != nil {
		return dreamJudged{}, err
	}
	verdict, err := dreamDecodeVerdict[dreamVerdict](answer)
	if err != nil {
		return dreamJudged{}, domain.WrapError(err, slog.String("project", key))
	}
	if verdict.Blocked == nil {
		return dreamJudged{}, domain.Error(errDreamJudgeFormat, "dream verdict has no blocked list", slog.String("project", key))
	}

	blockedFiles := map[string]bool{}
	for _, b := range verdict.Blocked {
		blockedFiles[b.File] = true
	}
	kept := slices.DeleteFunc(slices.Clone(valid), func(change dream.Change) bool {
		return dreamJudgeable(change) && blockedFiles[change.File]
	})
	return dreamJudged{kept: kept, blocked: verdict.Blocked}, nil
}

func (r *Runner) dreamArchiveStop(ctx context.Context, x *run, first bool, key string, valid []dream.Change, entries int) error {
	if first {
		return nil
	}
	raw, err := r.deps.Settings.Param(ctx, ParamDreamArchiveMaxPercent)
	if err != nil {
		return domain.WrapError(err, slog.String("param", ParamDreamArchiveMaxPercent))
	}
	percent, err := strconv.Atoi(raw)
	if err != nil {
		return domain.Error(domain.ErrValidation, "dream_archive_max_percent is not an integer", slog.String("value", raw))
	}

	archives := 0
	for _, change := range valid {
		if change.Kind == dream.KindArchive {
			archives++
		}
	}
	if archives <= dream.ArchiveCap(entries, percent) {
		return nil
	}
	x.count("stopped", 1)
	return domain.Error(domain.ErrConflict, "dream would archive too large a share of the project",
		slog.String("project", key), slog.Int("archives", archives), slog.Int("entries", entries))
}

func (r *Runner) dreamApplyAll(ctx context.Context, x *run, key string, valid []dream.Change) ([]dream.Applied, error) {
	applied := []dream.Applied{}
	for _, change := range valid {
		committed, err := r.dreamCommit(ctx, x.id, key, change)
		if err != nil {
			return nil, err
		}
		if committed.sha == "" {
			continue
		}
		change := committed.applied
		err = r.dreamRecord(ctx, x, client.CreateChangeRequest{Kind: change.Kind, Reason: change.Reason, Summary: change.Summary, Paths: change.Paths, CommitSHA: committed.sha})
		if err != nil {
			return nil, err
		}
		x.count(string(committed.applied.Kind), 1)
		applied = append(applied, committed.applied)
	}
	return applied, nil
}

func (r *Runner) dreamCommit(ctx context.Context, runID, key string, change dream.Change) (dreamCommitted, error) {
	var committed dreamCommitted
	err := gitutil.WithFileLock(r.cfg.Lock, func() error {
		applied, err := dream.Apply(dream.ApplyOptions{WorkDir: r.cfg.WorkDir, Project: key, RunID: runID, Now: time.Now()}, change)
		if err == nil {
			committed.applied = applied
			committed.sha, err = workrepo.CommitPaths(ctx, r.cfg.WorkDir, "dream: "+applied.Summary, applied.Paths)
		}
		if err == nil {
			return nil
		}
		return r.dreamAbort(ctx, err)
	})
	if err != nil {
		return dreamCommitted{}, domain.WrapError(err, slog.String("project", key), slog.String("file", change.File))
	}
	return committed, nil
}

func (r *Runner) dreamAbort(ctx context.Context, err error) error {
	if discardErr := workrepo.Discard(ctx, r.cfg.WorkDir); discardErr != nil {
		return errors.Join(err, discardErr)
	}
	return err
}

func (r *Runner) dreamRecord(ctx context.Context, x *run, req client.CreateChangeRequest) error {
	req.RunID = x.id
	req.Flow = string(Dream)
	_, err := r.deps.Pipeline.CreateChange(ctx, req)
	if err == nil {
		return nil
	}

	revertErr := gitutil.WithFileLock(r.cfg.Lock, func() error {
		_, err := workrepo.Revert(ctx, r.cfg.WorkDir, req.CommitSHA)
		return err
	})
	if revertErr != nil {
		return errors.Join(domain.WrapError(err, slog.String("sha", req.CommitSHA)), revertErr)
	}
	return domain.WrapError(err, slog.String("sha", req.CommitSHA))
}

func dreamReadEntries(memoryDir string) (string, error) {
	entries, err := os.ReadDir(memoryDir)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", domain.Error(err, "read memory directory failed", slog.String("memory_dir", memoryDir))
	}

	var out strings.Builder
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == layout.NotesIndexName() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		content, err := os.ReadFile(filepath.Join(memoryDir, entry.Name()))
		if err != nil {
			return "", domain.Error(err, "read memory entry failed", slog.String("file", entry.Name()))
		}
		out.WriteString("--- " + entry.Name() + " ---\n" + strings.TrimRight(string(content), "\n") + "\n")
	}
	return out.String(), nil
}

func dreamDecodeVerdict[T any](answer string) (T, error) {
	var verdict T
	body := strings.TrimSpace(answer)
	if strings.HasPrefix(body, dreamFenceOpen) && strings.HasSuffix(body, dreamFenceClose) {
		body = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(body, dreamFenceOpen), dreamFenceClose))
	}

	dec := json.NewDecoder(strings.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&verdict); err != nil {
		return verdict, domain.Error(errDreamJudgeFormat, "parse judge verdict failed", slog.String("cause", err.Error()))
	}
	if dec.More() {
		return verdict, domain.Error(errDreamJudgeFormat, "judge verdict has trailing data")
	}
	return verdict, nil
}
