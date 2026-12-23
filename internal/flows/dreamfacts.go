package flows

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/dream"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/topics"
	"claude-memory-sync/internal/workrepo"
)

const (
	dreamFactsPrompt        = "dream-facts"
	dreamFactsLiftPrompt    = "dream-facts-lift"
	dreamFactsJudgePrompt   = "dream-facts-judge"
	dreamFactsScanStep      = "facts:scan"
	dreamFactsLiftStep      = "facts:lift:"
	dreamFactsChunkSize     = 20
	dreamFactsLiftMinTopics = 2
	dreamJudgeOK            = "OK"
	dreamFactsMissingNote   = "(not found)"
	dreamFactsMissingFact   = "(no such fact)"
	dreamFactsLiftMessage   = "dream: lift facts to "
	dreamFactsLiftReason    = "generalised from sub-topics"
	dreamFactsMessagePrefix = "dream: facts "
)

const errDreamJudgeLines = flowError("dream judge answer is neither OK nor BLOCK lines")

var dreamJudgeBlockLine = regexp.MustCompile(`^BLOCK (\d+):`)

type dreamFactsWork struct {
	first bool
	order []string
	notes map[string][]string
}

type dreamFactsOutcome struct {
	Result   topics.FactResult `json:"result"`
	Blocked  int               `json:"blocked"`
	Filtered int               `json:"filtered"`
}

func (o *dreamFactsOutcome) add(part dreamFactsOutcome) {
	o.Result.Added += part.Result.Added
	o.Result.Sourced += part.Result.Sourced
	o.Result.Replaced += part.Result.Replaced
	o.Result.Dropped += part.Result.Dropped
	o.Result.Lifted += part.Result.Lifted
	o.Result.Rejected = append(o.Result.Rejected, part.Result.Rejected...)
	o.Result.Paths = slices.Compact(slices.Sorted(slices.Values(slices.Concat(o.Result.Paths, part.Result.Paths))))
	o.Blocked += part.Blocked
	o.Filtered += part.Filtered
}

func (r *Runner) dreamFacts(ctx context.Context, x *run, head string) (int, error) {
	before := x.failed
	work, err := r.dreamFactsScan(ctx, head)
	if err != nil {
		return 0, r.dreamStepFailed(ctx, x, dreamFactsScanStep, err)
	}
	changed, err := r.dreamFactsTopics(ctx, x, work)
	if err != nil {
		return 0, err
	}
	if err := r.dreamFactsLifts(ctx, x, work.first, changed); err != nil {
		return 0, err
	}
	return x.failed - before, nil
}

func (r *Runner) dreamStepFailed(ctx context.Context, x *run, name string, cause error) error {
	err := x.step(ctx, name, func(context.Context) (string, error) { return "", cause })
	if err != nil && ctx.Err() != nil {
		return domain.Error(ctx.Err(), "dream cancelled")
	}
	return nil
}

func (r *Runner) dreamFactsScan(ctx context.Context, head string) (dreamFactsWork, error) {
	marker, err := dream.FactsMarker(ctx, r.cfg.ReposDir)
	if err != nil {
		return dreamFactsWork{}, err
	}
	known, err := topics.Load(r.cfg.WorkDir)
	if err != nil {
		return dreamFactsWork{}, err
	}

	changed, err := r.dreamChangedSet(ctx, marker, head)
	if err != nil {
		return dreamFactsWork{}, err
	}

	work := dreamFactsWork{first: marker == "", notes: map[string][]string{}}
	var due []string
	for slug, topic := range known {
		notes, err := r.dreamDueNotes(topic, changed, work.first)
		if err != nil {
			return dreamFactsWork{}, err
		}
		if len(notes) > 0 {
			work.notes[slug] = notes
			due = append(due, slug)
		}
	}
	work.order = dreamFactsDeepestFirst(known, due)
	return work, nil
}

func (r *Runner) dreamChangedSet(ctx context.Context, marker, head string) (map[string]bool, error) {
	changed := map[string]bool{}
	if marker == "" {
		return changed, nil
	}
	paths, err := workrepo.ChangedPaths(ctx, r.cfg.WorkDir, marker, head)
	if err != nil {
		return nil, err
	}
	for _, p := range paths {
		changed[p] = true
	}
	return changed, nil
}

func (r *Runner) dreamDueNotes(topic topics.Topic, changed map[string]bool, first bool) ([]string, error) {
	var notes []string
	for _, entry := range topic.Entries {
		if !first && !changed[entry] {
			continue
		}
		_, err := os.Stat(filepath.Join(r.cfg.WorkDir, filepath.FromSlash(entry)))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, domain.Error(err, "stat note failed", slog.String("path", entry))
		}
		notes = append(notes, entry)
	}
	return notes, nil
}

func dreamFactsAncestors(known map[string]topics.Topic, slug string) []string {
	var chain []string
	seen := map[string]bool{slug: true}
	for parent := known[slug].Parent; parent != "" && !seen[parent]; parent = known[parent].Parent {
		if _, ok := known[parent]; !ok {
			break
		}
		seen[parent] = true
		chain = append(chain, parent)
	}
	return chain
}

func dreamFactsDeepestFirst(known map[string]topics.Topic, slugs []string) []string {
	depth := make(map[string]int, len(slugs))
	for _, slug := range slugs {
		depth[slug] = len(dreamFactsAncestors(known, slug))
	}
	return slices.SortedFunc(slices.Values(slugs), func(a, b string) int {
		return cmp.Or(cmp.Compare(depth[b], depth[a]), cmp.Compare(a, b))
	})
}

func (r *Runner) dreamFactsTopics(ctx context.Context, x *run, work dreamFactsWork) (map[string]bool, error) {
	changed := map[string]bool{}
	for _, slug := range work.order {
		paths, err := r.dreamFactsTopic(ctx, x, slug, work.notes[slug])
		if err != nil {
			if ctx.Err() != nil {
				return nil, domain.Error(ctx.Err(), "dream cancelled")
			}
			continue
		}
		for _, p := range paths {
			changed[p] = true
		}
	}
	return changed, nil
}

func (r *Runner) dreamFactsTopic(ctx context.Context, x *run, slug string, notes []string) ([]string, error) {
	var paths []string
	err := x.step(ctx, stepFactsPrefix+slug, func(ctx context.Context) (string, error) {
		out, err := r.dreamFactsTopicRun(ctx, x, slug, notes)
		if err != nil {
			return "", err
		}
		paths = out.Result.Paths
		return dreamFactsReport(x, out)
	})
	return paths, err
}

func (r *Runner) dreamFactsTopicRun(ctx context.Context, x *run, slug string, notes []string) (dreamFactsOutcome, error) {
	out := dreamFactsOutcome{Result: topics.FactResult{Rejected: []topics.Rejected{}}}
	for chunk := range slices.Chunk(notes, dreamFactsChunkSize) {
		part, err := r.dreamFactsChunk(ctx, x, slug, chunk)
		if err == nil {
			out.add(part)
			continue
		}
		if !out.Result.Changed() {
			return dreamFactsOutcome{}, err
		}
		cause := err
		return dreamFactsOutcome{}, gitutil.WithFileLock(r.cfg.Lock, func() error { return r.dreamAbort(ctx, cause) })
	}
	if !out.Result.Changed() {
		return out, nil
	}
	reason := "facts from " + strconv.Itoa(len(notes)) + " notes"
	if err := r.dreamFactsCommit(ctx, x, dreamFactsMessagePrefix+slug, reason, out.Result); err != nil {
		return dreamFactsOutcome{}, err
	}
	return out, nil
}

func (r *Runner) dreamFactsChunk(ctx context.Context, x *run, slug string, notes []string) (dreamFactsOutcome, error) {
	known, err := topics.Load(r.cfg.WorkDir)
	if err != nil {
		return dreamFactsOutcome{}, err
	}
	chain := dreamFactsAncestors(known, slug)

	var input strings.Builder
	input.WriteString("TOPIC: " + slug + "\nDESCRIPTION: " + known[slug].Description + "\nANCESTORS:\n")
	for _, ancestor := range chain {
		input.WriteString(ancestor + ": " + known[ancestor].Description + "\n")
	}
	if len(chain) == 0 {
		input.WriteString(dreamNoValue + "\n")
	}
	input.WriteString("FACTS ALREADY STATED:\n" + dreamFactsLines(known, slices.Concat([]string{slug}, chain)))
	input.WriteString("ALREADY TAKEN FROM THESE NOTES:\n" + dreamFactsTaken(known, slices.Concat([]string{slug}, chain), notes) + "NOTES:\n")
	for _, note := range notes {
		content, err := r.dreamReadNote(note)
		if err != nil {
			return dreamFactsOutcome{}, err
		}
		input.WriteString("--- " + note + " ---\n" + strings.TrimRight(content, "\n") + "\n")
	}

	text, err := x.ask(ctx, dreamFactsPrompt, ParamSynthModel, input.String())
	if err != nil {
		return dreamFactsOutcome{}, err
	}
	ops, err := topics.ParseFactPlan(text)
	if err != nil {
		return dreamFactsOutcome{}, domain.Error(err, "parse dream facts plan failed", slog.String("topic", slug))
	}
	total := len(ops)
	ops = slices.DeleteFunc(ops, func(op topics.FactOp) bool {
		return op.Kind == topics.FactLift || (op.Kind == topics.FactAdd && op.Slug != slug)
	})
	scope := topics.FactScope{Targets: slices.Concat([]string{slug}, chain), Sources: notes}
	return r.dreamFactsSettle(ctx, x, known, ops, scope, total-len(ops))
}

func (r *Runner) dreamFactsSettle(ctx context.Context, x *run, known map[string]topics.Topic, ops []topics.FactOp, scope topics.FactScope, filtered int) (dreamFactsOutcome, error) {
	kept, blocked, err := r.dreamFactsJudge(ctx, x, known, ops)
	if err != nil {
		return dreamFactsOutcome{}, err
	}
	out := dreamFactsOutcome{Blocked: blocked, Filtered: filtered}
	if len(kept) == 0 {
		return out, nil
	}

	err = gitutil.WithFileLock(r.cfg.Lock, func() error {
		var err error
		out.Result, err = topics.ApplyFacts(r.cfg.WorkDir, kept, scope)
		if err == nil {
			return nil
		}
		return r.dreamAbort(ctx, err)
	})
	if err != nil {
		return dreamFactsOutcome{}, err
	}
	return out, nil
}

func (r *Runner) dreamFactsCommit(ctx context.Context, x *run, message, reason string, result topics.FactResult) error {
	var sha string
	err := gitutil.WithFileLock(r.cfg.Lock, func() error {
		var err error
		sha, err = workrepo.CommitPaths(ctx, r.cfg.WorkDir, message, result.Paths)
		if err == nil {
			return nil
		}
		return r.dreamAbort(ctx, err)
	})
	if err != nil || sha == "" {
		return err
	}
	return r.dreamRecord(ctx, x, client.CreateChangeRequest{
		Kind:      changes.KindFacts,
		Reason:    reason,
		Summary:   result.Summary(),
		Paths:     result.Paths,
		CommitSHA: sha,
	})
}

func (r *Runner) dreamFactsLifts(ctx context.Context, x *run, first bool, changed map[string]bool) error {
	known, err := topics.Load(r.cfg.WorkDir)
	if err != nil {
		return r.dreamStepFailed(ctx, x, dreamFactsLiftStep+"scan", err)
	}
	parents := map[string]bool{}
	for _, topic := range known {
		if _, ok := known[topic.Parent]; ok {
			parents[topic.Parent] = true
		}
	}
	for _, slug := range dreamFactsDeepestFirst(known, slices.Collect(maps.Keys(parents))) {
		if err := r.dreamFactsLift(ctx, x, first, changed, slug); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) dreamFactsLift(ctx context.Context, x *run, first bool, changed map[string]bool, slug string) error {
	known, err := topics.Load(r.cfg.WorkDir)
	if err != nil {
		return r.dreamStepFailed(ctx, x, dreamFactsLiftStep+slug, err)
	}
	children := dreamFactsLiftChildren(known, slug, first, changed)
	if children == nil {
		return nil
	}

	err = x.step(ctx, dreamFactsLiftStep+slug, func(ctx context.Context) (string, error) {
		out, err := r.dreamFactsLiftRun(ctx, x, known, slug, children)
		if err != nil {
			return "", err
		}
		return dreamFactsReport(x, out)
	})
	if err != nil && ctx.Err() != nil {
		return domain.Error(ctx.Err(), "dream cancelled")
	}
	return nil
}

func dreamFactsLiftChildren(known map[string]topics.Topic, slug string, first bool, changed map[string]bool) []string {
	var holders []string
	touched := first
	for _, child := range slices.Sorted(maps.Keys(known)) {
		if known[child].Parent != slug || len(known[child].Facts) == 0 {
			continue
		}
		holders = append(holders, child)
		touched = touched || changed[topics.Path(child)]
	}
	if len(holders) < dreamFactsLiftMinTopics || !touched {
		return nil
	}
	return holders
}

func (r *Runner) dreamFactsLiftRun(ctx context.Context, x *run, known map[string]topics.Topic, slug string, children []string) (dreamFactsOutcome, error) {
	var input strings.Builder
	input.WriteString("TOPIC: " + slug + "\nDESCRIPTION: " + known[slug].Description + "\nFACTS:\n" + dreamFactsLines(known, []string{slug}) + "SUB-TOPICS:\n")
	for _, child := range children {
		input.WriteString("--- " + child + " ---\ndescription: " + known[child].Description + "\nfacts:\n" + dreamFactsLines(known, []string{child}))
	}

	text, err := x.ask(ctx, dreamFactsLiftPrompt, ParamSynthModel, input.String())
	if err != nil {
		return dreamFactsOutcome{}, err
	}
	ops, err := topics.ParseFactPlan(text)
	if err != nil {
		return dreamFactsOutcome{}, domain.Error(err, "parse dream facts plan failed", slog.String("topic", slug))
	}
	total := len(ops)
	ops = slices.DeleteFunc(ops, func(op topics.FactOp) bool { return op.Kind != topics.FactLift || op.Slug != slug })
	out, err := r.dreamFactsSettle(ctx, x, known, ops, topics.FactScope{Targets: []string{slug}}, total-len(ops))
	if err != nil {
		return dreamFactsOutcome{}, err
	}
	if !out.Result.Changed() {
		return out, nil
	}
	if err := r.dreamFactsCommit(ctx, x, dreamFactsLiftMessage+slug, dreamFactsLiftReason, out.Result); err != nil {
		return dreamFactsOutcome{}, err
	}
	return out, nil
}

func (r *Runner) dreamFactsJudge(ctx context.Context, x *run, known map[string]topics.Topic, ops []topics.FactOp) ([]topics.FactOp, int, error) {
	var input strings.Builder
	judged := map[int]bool{}
	for i, op := range ops {
		if op.Kind == topics.FactSource || op.Kind == topics.FactDrop {
			continue
		}
		section, err := r.dreamFactsJudgeOp(known, i+1, op)
		if err != nil {
			return nil, 0, err
		}
		judged[i+1] = true
		input.WriteString(section)
	}
	if len(judged) == 0 {
		return ops, 0, nil
	}

	answer, err := x.ask(ctx, dreamFactsJudgePrompt, ParamFidelityModel, input.String())
	if err != nil {
		return nil, 0, err
	}
	blocked, err := dreamJudgeBlocked(answer, judged)
	if err != nil {
		return nil, 0, err
	}
	kept := make([]topics.FactOp, 0, len(ops))
	for i, op := range ops {
		if _, isBlocked := blocked[i+1]; !isBlocked {
			kept = append(kept, op)
		}
	}
	return kept, len(blocked), nil
}

func dreamJudgeBlocked(answer string, judged map[int]bool) (map[int]string, error) {
	text := strings.TrimSpace(answer)
	if text == dreamJudgeOK {
		return map[int]string{}, nil
	}

	blocked := map[int]string{}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		match := dreamJudgeBlockLine.FindStringSubmatch(line)
		if match == nil {
			return nil, domain.Error(errDreamJudgeLines, "dream judge answer line not understood")
		}
		number, err := strconv.Atoi(match[1])
		if err != nil || !judged[number] {
			return nil, domain.Error(errDreamJudgeLines, "dream judge blocked an unknown op")
		}
		blocked[number] = line
	}
	if len(blocked) == 0 {
		return nil, domain.Error(errDreamJudgeLines, "dream judge answer is empty")
	}
	return blocked, nil
}

func (r *Runner) dreamFactsJudgeOp(known map[string]topics.Topic, number int, op topics.FactOp) (string, error) {
	target := op.Slug
	if op.Kind == topics.FactReplace {
		target = fmt.Sprintf("%s#%d", op.Slug, op.Index)
	}

	var section strings.Builder
	section.WriteString("OP " + strconv.Itoa(number) + "\nkind: " + string(op.Kind) + "\ntarget: " + target + "\ntext: " + op.Text + "\n")
	if op.Kind == topics.FactReplace {
		section.WriteString("old text: " + dreamFactsText(known, topics.FactRef{Slug: op.Slug, Index: op.Index}) + "\n")
	}
	if op.Kind == topics.FactLift {
		section.WriteString("generalises:\n")
		for _, ref := range op.From {
			fmt.Fprintf(&section, "%s#%d: %s\n", ref.Slug, ref.Index, dreamFactsText(known, ref))
		}
	}
	if len(op.Sources) > 0 {
		section.WriteString("sources:\n")
	}
	for _, source := range op.Sources {
		content, err := r.dreamReadNote(source)
		if errors.Is(err, os.ErrNotExist) {
			content, err = dreamFactsMissingNote, nil
		}
		if err != nil {
			return "", err
		}
		section.WriteString("--- " + source + " ---\n" + strings.TrimRight(content, "\n") + "\n")
	}
	return section.String(), nil
}

func (r *Runner) dreamReadNote(rel string) (string, error) {
	root, err := os.OpenRoot(r.cfg.WorkDir)
	if err != nil {
		return "", domain.Error(err, "open work dir failed")
	}
	defer root.Close()

	content, err := root.ReadFile(rel)
	if err != nil {
		return "", domain.Error(err, "read note failed", slog.String("path", rel))
	}
	return string(content), nil
}

func dreamFactsText(known map[string]topics.Topic, ref topics.FactRef) string {
	facts := known[ref.Slug].Facts
	if ref.Index < 1 || ref.Index > len(facts) {
		return dreamFactsMissingFact
	}
	return facts[ref.Index-1].Text
}

func dreamFactsLines(known map[string]topics.Topic, slugs []string) string {
	var lines strings.Builder
	for _, slug := range slugs {
		for i, fact := range known[slug].Facts {
			fmt.Fprintf(&lines, "%s#%d: %s\n", slug, i+1, fact.Text)
		}
	}
	if lines.Len() == 0 {
		return dreamNoValue + "\n"
	}
	return lines.String()
}

func dreamFactsTaken(known map[string]topics.Topic, skip, notes []string) string {
	var lines strings.Builder
	for _, slug := range slices.Sorted(maps.Keys(known)) {
		if slices.Contains(skip, slug) {
			continue
		}
		for i, fact := range known[slug].Facts {
			if !slices.ContainsFunc(fact.Sources, func(source string) bool { return slices.Contains(notes, source) }) {
				continue
			}
			fmt.Fprintf(&lines, "%s#%d: %s\n", slug, i+1, fact.Text)
		}
	}
	if lines.Len() == 0 {
		return dreamNoValue + "\n"
	}
	return lines.String()
}

func dreamFactsReport(x *run, out dreamFactsOutcome) (string, error) {
	x.count("facts_added", out.Result.Added)
	x.count("facts_sourced", out.Result.Sourced)
	x.count("facts_replaced", out.Result.Replaced)
	x.count("facts_dropped", out.Result.Dropped)
	x.count("facts_lifted", out.Result.Lifted)
	x.count("facts_blocked", out.Blocked)
	x.count("facts_rejected", len(out.Result.Rejected)+out.Filtered)

	encoded, err := json.Marshal(out)
	if err != nil {
		return "", domain.Error(err, "encode dream facts result failed")
	}
	return string(encoded), nil
}
