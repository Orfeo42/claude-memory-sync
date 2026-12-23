package flows

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/dream"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/topics"
	"claude-memory-sync/internal/workrepo"
)

const (
	dreamTopicsPrompt        = "dream-topics"
	dreamTopicsCuratePrompt  = "dream-topics-curate"
	dreamTopicsReason        = "sorted by topic"
	dreamTopicsCurateReason  = "topics curated"
	dreamTopicsCurateMessage = "dream: curate topics"
	dreamTopicsCurateStep    = "topics:curate"
	dreamTopicsRebuildStep   = "topics:rebuild"
	dreamTopicsRebuildMsg    = "dream: rebuild topic pages"
	dreamTopicsRebuildReason = "rebuilt topic pages and index"
	dreamNoValue             = "-"
	dreamTopicRootsMax       = 7
)

type dreamTopicsOptions struct {
	project string
	message string
	reason  string
	prune   bool
}

type dreamTopicsApplied struct {
	result topics.Result
	sha    string
}

type dreamTopicsFailed struct {
	factsOff  bool
	facts     int
	rules     int
	rulesHold bool
}

func (r *Runner) dreamTopics(ctx context.Context, x *run, scope dreamScope) (dreamTopicsFailed, error) {
	committed := false
	for _, key := range slices.Compact(slices.Sorted(slices.Values(slices.Concat(scope.visit, scope.all)))) {
		done, err := r.dreamTopicsProject(ctx, x, key, slices.Contains(scope.visit, key))
		if err != nil {
			if ctx.Err() != nil {
				return dreamTopicsFailed{}, domain.Error(ctx.Err(), "dream cancelled")
			}
			continue
		}
		committed = committed || done
	}
	if err := r.dreamTopicsCurate(ctx, x, scope, committed); err != nil {
		return dreamTopicsFailed{}, err
	}
	factsOff, factsFailed, err := r.dreamFactsStage(ctx, x, scope.head)
	if err != nil {
		return dreamTopicsFailed{}, err
	}
	rulesFailed, rulesHold, err := r.dreamRules(ctx, x, scope.head)
	if err != nil {
		return dreamTopicsFailed{}, err
	}
	if err := r.dreamSkills(ctx, x); err != nil {
		return dreamTopicsFailed{}, err
	}
	return dreamTopicsFailed{factsOff: factsOff, facts: factsFailed, rules: rulesFailed, rulesHold: rulesHold}, r.dreamTopicsRebuild(ctx, x)
}

func (r *Runner) dreamFactsStage(ctx context.Context, x *run, head string) (bool, int, error) {
	pages, err := r.deps.Settings.Param(ctx, ParamKnowledgePages)
	if err != nil {
		return false, 0, domain.WrapError(err, slog.String("param", ParamKnowledgePages))
	}
	if pages != "true" {
		return true, 0, x.mark(ctx, stepFacts, "knowledge pages are off (setting knowledge_pages)")
	}
	failed, err := r.dreamFacts(ctx, x, head)
	return false, failed, err
}

func (r *Runner) dreamTopicsProject(ctx context.Context, x *run, key string, forced bool) (bool, error) {
	entries, err := dream.ReadEntries(r.cfg.WorkDir, key)
	if err != nil {
		return false, x.step(ctx, stepTopicsPrefix+key, func(context.Context) (string, error) { return "", err })
	}
	if len(entries) == 0 {
		return false, nil
	}
	if !forced {
		unsorted, err := r.dreamTopicsUnsorted(key, slices.Sorted(maps.Keys(entries)))
		if err != nil {
			return false, x.step(ctx, stepTopicsPrefix+key, func(context.Context) (string, error) { return "", err })
		}
		if !unsorted {
			return false, nil
		}
	}

	committed := false
	err = x.step(ctx, stepTopicsPrefix+key, func(ctx context.Context) (string, error) {
		applied, err := r.dreamTopicsSort(ctx, x, key, slices.Sorted(maps.Keys(entries)))
		if err != nil {
			return "", err
		}
		committed = applied.sha != ""
		x.count("topics_created", len(applied.result.Created))
		x.count("topics_linked", applied.result.Linked)
		x.count("topics_rejected", len(applied.result.Rejected))
		out, err := json.Marshal(applied.result)
		if err != nil {
			return "", domain.Error(err, "encode dream topics result failed", slog.String("project", key))
		}
		return string(out), nil
	})
	return committed, err
}

func (r *Runner) dreamTopicsUnsorted(key string, files []string) (bool, error) {
	known, err := topics.Load(r.cfg.WorkDir)
	if err != nil {
		return false, err
	}
	members := map[string]bool{}
	for _, topic := range known {
		for _, entry := range topic.Entries {
			members[entry] = true
		}
	}
	return slices.ContainsFunc(files, func(file string) bool { return !members[layout.Note(key, file)] }), nil
}

func (r *Runner) dreamTopicsSort(ctx context.Context, x *run, key string, files []string) (dreamTopicsApplied, error) {
	known, err := topics.Load(r.cfg.WorkDir)
	if err != nil {
		return dreamTopicsApplied{}, err
	}
	slugs := slices.Sorted(maps.Keys(known))

	var input strings.Builder
	input.WriteString("PROJECT: " + key + "\nTOPICS:\n")
	for _, slug := range slugs {
		topic := known[slug]
		input.WriteString(slug + " (" + strconv.Itoa(len(topic.Entries)) + ") parent=" + dreamOrDash(topic.Parent) + " : " + topic.Description + "\n")
	}
	input.WriteString("ENTRIES:\n")
	for _, file := range files {
		rel := layout.Note(key, file)
		doc, err := r.dreamEntryDoc(rel)
		if err != nil {
			return dreamTopicsApplied{}, err
		}
		var member []string
		for _, slug := range slugs {
			if slices.Contains(known[slug].Entries, rel) {
				member = append(member, slug)
			}
		}
		input.WriteString("--- " + file + " ---\nname: " + doc.Name + "\ntype: " + doc.Type + "\ntopics: " + dreamOrDash(strings.Join(member, ", ")) + "\ndescription: " + doc.Description + "\n")
	}

	text, err := x.ask(ctx, dreamTopicsPrompt, ParamSynthModel, input.String())
	if err != nil {
		return dreamTopicsApplied{}, err
	}
	plan, err := topics.ParsePlan(strings.NewReader(text))
	if err != nil {
		return dreamTopicsApplied{}, domain.Error(err, "parse dream topics plan failed", slog.String("project", key))
	}
	return r.dreamTopicsApply(ctx, x, plan, dreamTopicsOptions{project: key, message: "dream: topics for " + key, reason: dreamTopicsReason, prune: true})
}

func (r *Runner) dreamTopicsCurate(ctx context.Context, x *run, scope dreamScope, committed bool) error {
	known, err := topics.Load(r.cfg.WorkDir)
	if err != nil {
		return r.dreamTopicsCurateFailed(ctx, x, err)
	}
	due, err := r.dreamTopicsCurateDue(ctx, scope, committed, known)
	if err != nil {
		return r.dreamTopicsCurateFailed(ctx, x, err)
	}
	if !due {
		return nil
	}

	err = x.step(ctx, dreamTopicsCurateStep, func(ctx context.Context) (string, error) {
		applied, err := r.dreamTopicsCurateRun(ctx, x, known)
		if err != nil {
			return "", err
		}
		x.count("topics_merged", len(applied.result.Merged))
		x.count("topics_rejected", len(applied.result.Rejected))
		out, err := json.Marshal(applied.result)
		if err != nil {
			return "", domain.Error(err, "encode dream topics result failed")
		}
		return string(out), nil
	})
	if err != nil && ctx.Err() != nil {
		return domain.Error(ctx.Err(), "dream cancelled")
	}
	return nil
}

func (r *Runner) dreamTopicsCurateDue(ctx context.Context, scope dreamScope, committed bool, known map[string]topics.Topic) (bool, error) {
	if len(known) == 0 {
		return false, nil
	}
	roots := 0
	for _, topic := range known {
		if _, ok := known[topic.Parent]; !ok {
			roots++
		}
	}
	if committed || roots > dreamTopicRootsMax {
		return true, nil
	}
	if scope.first {
		return false, nil
	}
	changed, err := workrepo.ChangedPaths(ctx, r.cfg.WorkDir, scope.marker, scope.head)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(changed, func(p string) bool { return layout.Within(p, layout.TopicsDir()) }), nil
}

func (r *Runner) dreamTopicsCurateFailed(ctx context.Context, x *run, cause error) error {
	err := x.step(ctx, dreamTopicsCurateStep, func(context.Context) (string, error) { return "", cause })
	if err != nil && ctx.Err() != nil {
		return domain.Error(ctx.Err(), "dream cancelled")
	}
	return nil
}

func (r *Runner) dreamTopicsCurateRun(ctx context.Context, x *run, known map[string]topics.Topic) (dreamTopicsApplied, error) {
	var input strings.Builder
	input.WriteString("TOPICS:\n")
	for _, slug := range slices.Sorted(maps.Keys(known)) {
		topic := known[slug]
		related := make([]string, 0, len(topic.Related))
		for _, relation := range topic.Related {
			related = append(related, relation.Slug+" ("+relation.Reason+")")
		}
		input.WriteString("--- " + slug + " ---\ndescription: " + topic.Description + "\nparent: " + dreamOrDash(topic.Parent) +
			"\nrelated: " + dreamOrDash(strings.Join(related, "; ")) + "\nentries:\n")
		for _, entry := range topic.Entries {
			doc, err := r.dreamEntryDoc(entry)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return dreamTopicsApplied{}, err
			}
			input.WriteString(entry + " | " + doc.Name + " | " + doc.Description + "\n")
		}
	}

	text, err := x.ask(ctx, dreamTopicsCuratePrompt, ParamSynthModel, input.String())
	if err != nil {
		return dreamTopicsApplied{}, err
	}
	plan, err := topics.ParsePlan(strings.NewReader(text))
	if err != nil {
		return dreamTopicsApplied{}, domain.Error(err, "parse dream topics plan failed")
	}
	return r.dreamTopicsApply(ctx, x, plan, dreamTopicsOptions{message: dreamTopicsCurateMessage, reason: dreamTopicsCurateReason})
}

func (r *Runner) dreamTopicsApply(ctx context.Context, x *run, plan topics.Plan, opts dreamTopicsOptions) (dreamTopicsApplied, error) {
	var applied dreamTopicsApplied
	var paths []string
	err := gitutil.WithFileLock(r.cfg.Lock, func() error {
		var err error
		if opts.prune {
			paths, err = topics.Prune(r.cfg.WorkDir)
		}
		if err == nil {
			applied.result, err = topics.Apply(r.cfg.WorkDir, opts.project, plan.Ops)
		}
		if err == nil {
			paths = slices.Compact(slices.Sorted(slices.Values(slices.Concat(paths, applied.result.Paths))))
			applied.sha, err = workrepo.CommitPaths(ctx, r.cfg.WorkDir, opts.message, paths)
		}
		if err == nil {
			return nil
		}
		return r.dreamAbort(ctx, err)
	})
	if err != nil {
		return dreamTopicsApplied{}, domain.WrapError(err, slog.String("project", opts.project))
	}
	if applied.sha == "" {
		return applied, nil
	}

	err = r.dreamRecord(ctx, x, client.CreateChangeRequest{
		Kind:      changes.KindTopics,
		Reason:    opts.reason,
		Summary:   applied.result.Summary(),
		Paths:     paths,
		CommitSHA: applied.sha,
	})
	if err != nil {
		return dreamTopicsApplied{}, err
	}
	return applied, nil
}

func (r *Runner) dreamTopicsRebuild(ctx context.Context, x *run) error {
	err := x.step(ctx, dreamTopicsRebuildStep, func(ctx context.Context) (string, error) {
		var paths []string
		var sha string
		err := gitutil.WithFileLock(r.cfg.Lock, func() error {
			var err error
			paths, err = topics.Rebuild(r.cfg.WorkDir)
			if err == nil && len(paths) > 0 {
				sha, err = workrepo.CommitPaths(ctx, r.cfg.WorkDir, dreamTopicsRebuildMsg, paths)
			}
			if err == nil {
				return nil
			}
			return r.dreamAbort(ctx, err)
		})
		if err != nil {
			return "", err
		}
		if sha == "" {
			return "topic pages already up to date", nil
		}

		summary := "rebuilt " + strconv.Itoa(len(paths)) + " topic files"
		err = r.dreamRecord(ctx, x, client.CreateChangeRequest{
			Kind:      changes.KindTopics,
			Reason:    dreamTopicsRebuildReason,
			Summary:   summary,
			Paths:     paths,
			CommitSHA: sha,
		})
		if err != nil {
			return "", err
		}
		return summary, nil
	})
	if err != nil && ctx.Err() != nil {
		return domain.Error(ctx.Err(), "dream cancelled")
	}
	return nil
}

func (r *Runner) dreamEntryDoc(rel string) (frontmatter.Document, error) {
	content, err := os.ReadFile(filepath.Join(r.cfg.WorkDir, rel))
	if err != nil {
		return frontmatter.Document{}, domain.Error(err, "read memory entry failed", slog.String("path", rel))
	}
	doc, err := frontmatter.Parse(content)
	if errors.Is(err, frontmatter.ErrMalformed) || errors.Is(err, frontmatter.ErrToolShaped) {
		return frontmatter.Document{}, nil
	}
	return doc, err
}

func dreamOrDash(value string) string {
	if value == "" {
		return dreamNoValue
	}
	return value
}
