package flows

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/dream"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/lift"
	"claude-memory-sync/internal/notify"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/topics"
	"claude-memory-sync/internal/workrepo"
)

const (
	dreamRulesSelectPrompt      = "dream-rules-select"
	dreamRulesPrompt            = "dream-rules"
	dreamRulesJudgePrompt       = "dream-rules-judge"
	dreamRulesFixPrompt         = "dream-rules-fix"
	dreamRulesScanStep          = "rules:scan"
	dreamRulesChunkSize         = 20
	dreamRulesSelectMax         = 5
	dreamRulesSourceFlow        = "dream"
	dreamRulesRetryStep         = "rules:save_retry"
	dreamRulesProposalMax       = 500
	dreamRulesWaitingText       = "a proposal for this file is waiting for a decision"
	dreamRulesReviewReasonLoads = "New rule without applies_to: it would load in every session."
	dreamRulesReviewReasonLost  = "This change removes the rule's applies_to: it would then load in every session."
	dreamRulesRetryNote         = "PREVIOUS ANSWER REJECTED:\n"
	dreamRulesRetryTail         = "\nOutput only operations in the required format, or NOTHING."
)

type dreamRulesWork struct {
	order []string
	notes map[string][]string
}

type dreamRulesChunkOps struct {
	verdicts []lift.Verdict
	skip     map[int]bool
	blocked  map[int]string
	facts    lift.Facts
}

type dreamRulesCatalogue struct {
	paths []string
	text  string
}

type dreamRulesBatch struct {
	paths []string
	text  string
}

type dreamRulesReason struct {
	Target string `json:"target"`
	Reason string `json:"reason"`
}

type dreamRulesOutcome struct {
	Written  []string           `json:"written"`
	Covered  []string           `json:"covered"`
	Review   []string           `json:"review"`
	Waiting  []dreamRulesReason `json:"waiting"`
	Blocked  []dreamRulesReason `json:"blocked"`
	Rejected []dreamRulesReason `json:"rejected"`
	archived int
}

func (r *Runner) dreamRules(ctx context.Context, x *run, head string) (int, bool, error) {
	before := x.failed
	retryPath := filepath.Join(filepath.Dir(r.cfg.Lock), dream.RulesRetryFile)
	work, err := r.dreamRulesScan(ctx, head, retryPath)
	if err != nil {
		if stepErr := r.dreamStepFailed(ctx, x, dreamRulesScanStep, err); stepErr != nil {
			return 0, true, stepErr
		}
		return x.failed - before, true, nil
	}

	retry := []string{}
	for _, slug := range work.order {
		var waiting bool
		err := x.step(ctx, stepRulesPrefix+slug, func(ctx context.Context) (string, error) {
			out, topicWaiting, err := r.dreamRulesTopic(ctx, x, slug, work.notes[slug])
			waiting = topicWaiting
			return out, err
		})
		if err != nil && ctx.Err() != nil {
			return 0, true, domain.Error(ctx.Err(), "dream cancelled")
		}
		if err != nil || waiting {
			retry = append(retry, slug)
		}
	}

	if err := dream.SaveRulesRetry(retryPath, retry); err != nil {
		if stepErr := r.dreamStepFailed(ctx, x, dreamRulesRetryStep, err); stepErr != nil {
			return 0, true, stepErr
		}
		return x.failed - before, true, nil
	}
	return x.failed - before, false, nil
}

func (r *Runner) dreamRulesScan(ctx context.Context, head, retryPath string) (dreamRulesWork, error) {
	marker, err := dream.RulesMarker(ctx, r.cfg.ReposDir)
	if err != nil {
		return dreamRulesWork{}, err
	}
	known, err := topics.Load(r.cfg.WorkDir)
	if err != nil {
		return dreamRulesWork{}, err
	}
	changed, err := r.dreamChangedSet(ctx, marker, head)
	if err != nil {
		return dreamRulesWork{}, err
	}
	retry, err := dream.LoadRulesRetry(retryPath)
	if err != nil {
		return dreamRulesWork{}, err
	}

	work := dreamRulesWork{notes: map[string][]string{}}
	taken := map[string]bool{}
	for _, slug := range slices.Sorted(maps.Keys(known)) {
		due, err := r.dreamDueNotes(known[slug], changed, marker == "" || slices.Contains(retry, slug))
		if err != nil {
			return dreamRulesWork{}, err
		}
		due = slices.DeleteFunc(due, func(note string) bool { return taken[note] })
		if len(due) == 0 {
			continue
		}
		for _, note := range due {
			taken[note] = true
		}
		work.order = append(work.order, slug)
		work.notes[slug] = due
	}
	return work, nil
}

func (r *Runner) dreamRulesTopic(ctx context.Context, x *run, slug string, notes []string) (string, bool, error) {
	out := dreamRulesOutcome{Written: []string{}, Covered: []string{}, Review: []string{}, Waiting: []dreamRulesReason{}, Blocked: []dreamRulesReason{}, Rejected: []dreamRulesReason{}}
	var runErr error
	for chunk := range slices.Chunk(notes, dreamRulesChunkSize) {
		runErr = r.dreamRulesChunk(ctx, x, slug, chunk, &out)
		if runErr != nil {
			break
		}
	}

	x.count("rules_written", len(out.Written))
	x.count("rules_covered", len(out.Covered))
	x.count("rules_notes_archived", out.archived)
	x.count("rules_review", len(out.Review))
	x.count("rules_waiting", len(out.Waiting))
	x.count("rules_blocked", len(out.Blocked))
	x.count("rules_rejected", len(out.Rejected))

	encoded, err := json.Marshal(out)
	if err != nil {
		return "", len(out.Waiting) > 0, errors.Join(runErr, domain.Error(err, "encode dream rules result failed"))
	}
	return string(encoded), len(out.Waiting) > 0, runErr
}

func (r *Runner) dreamRulesChunk(ctx context.Context, x *run, slug string, chunk []string, out *dreamRulesOutcome) error {
	batch, err := r.dreamRulesBatch(chunk)
	if err != nil || len(batch.paths) == 0 {
		return err
	}
	ops, err := r.dreamRulesPlan(ctx, x, slug, batch)
	if err != nil || len(ops) == 0 {
		return err
	}
	chunkOps, err := r.dreamRulesDecide(ctx, ops, batch, out)
	if err != nil {
		return err
	}
	chunkOps.blocked, err = r.dreamRulesJudge(ctx, x, chunkOps.verdicts, chunkOps.skip)
	if err != nil {
		return err
	}
	if err := r.dreamRulesFix(ctx, x, chunkOps); err != nil {
		return err
	}
	return r.dreamRulesSettle(ctx, x, chunkOps, out)
}

func (r *Runner) dreamRulesDecide(ctx context.Context, ops []lift.Op, batch dreamRulesBatch, out *dreamRulesOutcome) (dreamRulesChunkOps, error) {
	waitingTargets, err := r.dreamRulesWaitingTargets(ctx)
	if err != nil {
		return dreamRulesChunkOps{}, err
	}

	notes := map[string]bool{}
	for _, note := range batch.paths {
		notes[note] = true
	}
	facts := lift.Facts{WorkDir: r.cfg.WorkDir, Notes: notes}
	verdicts := lift.Decide(ops, facts)
	skip := map[int]bool{}
	for i, verdict := range verdicts {
		if verdict.Decision != lift.DecisionReject && waitingTargets[verdict.Op.Target] {
			skip[i] = true
			out.Waiting = append(out.Waiting, dreamRulesReason{Target: verdict.Op.Target, Reason: dreamRulesWaitingText})
		}
	}
	return dreamRulesChunkOps{verdicts: verdicts, skip: skip, facts: facts}, nil
}

func (r *Runner) dreamRulesWaitingTargets(ctx context.Context) (map[string]bool, error) {
	targets := map[string]bool{}
	for _, status := range []pipeline.Status{pipeline.StatusPending, pipeline.StatusApproved} {
		found, err := r.deps.Pipeline.List(ctx, client.ListParams{Status: &status, Limit: dreamRulesProposalMax})
		if err != nil {
			return nil, domain.WrapError(err, slog.String("status", string(status)))
		}
		for _, proposal := range found {
			for _, file := range proposal.Files {
				targets[file.TargetPath] = true
			}
		}
	}
	return targets, nil
}

func (r *Runner) dreamRulesPlan(ctx context.Context, x *run, slug string, batch dreamRulesBatch) ([]lift.Op, error) {
	known, err := topics.Load(r.cfg.WorkDir)
	if err != nil {
		return nil, err
	}
	catalogue, err := r.dreamRulesCatalogue()
	if err != nil {
		return nil, err
	}

	header := "TOPIC: " + slug + " — " + known[slug].Description + "\n"
	existing, err := r.dreamRulesSelect(ctx, x, header, catalogue, batch)
	if err != nil {
		return nil, err
	}
	var input strings.Builder
	input.WriteString(header + "CATALOGUE:\n" + catalogue.text + "EXISTING:\n")
	for _, file := range existing {
		content, err := r.dreamReadNote(file)
		if err != nil {
			return nil, err
		}
		input.WriteString(dreamFileSection(file, content))
	}
	input.WriteString("NOTES:\n" + batch.text)

	text, err := x.ask(ctx, dreamRulesPrompt, ParamSynthModel, input.String())
	if err != nil {
		return nil, err
	}
	ops, parseErr := lift.Parse(strings.NewReader(text))
	if parseErr == nil {
		return ops, nil
	}

	x.count("rules_plan_retries", 1)
	input.WriteString(dreamRulesRetryNote + parseErr.Error() + dreamRulesRetryTail)
	text, err = x.ask(ctx, dreamRulesPrompt, ParamSynthModel, input.String())
	if err != nil {
		return nil, err
	}
	ops, err = lift.Parse(strings.NewReader(text))
	if err != nil {
		return nil, domain.Error(err, "parse dream rules plan failed", slog.String("topic", slug))
	}
	return ops, nil
}

func (r *Runner) dreamRulesBatch(chunk []string) (dreamRulesBatch, error) {
	var batch dreamRulesBatch
	var text strings.Builder
	for _, note := range chunk {
		content, err := r.dreamReadNote(note)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return dreamRulesBatch{}, err
		}
		batch.paths = append(batch.paths, note)
		text.WriteString(dreamFileSection(note, content))
	}
	batch.text = text.String()
	return batch, nil
}

func dreamFileSection(file, content string) string {
	return "--- " + file + " ---\n" + strings.TrimRight(content, "\n") + "\n"
}

func (r *Runner) dreamRulesCatalogue() (dreamRulesCatalogue, error) {
	paths, err := r.dreamRulesPaths()
	if err != nil {
		return dreamRulesCatalogue{}, err
	}
	var text strings.Builder
	for _, file := range paths {
		content, err := r.dreamReadNote(file)
		if err != nil {
			return dreamRulesCatalogue{}, err
		}
		text.WriteString(file + " — " + dreamRulesDescribe(content, layout.Within(file, layout.RulesDir())) + "\n")
	}
	return dreamRulesCatalogue{paths: paths, text: text.String()}, nil
}

func (r *Runner) dreamRulesPaths() ([]string, error) {
	var paths []string
	rules, err := dreamReadDir(filepath.Join(r.cfg.WorkDir, filepath.FromSlash(layout.RulesDir())))
	if err != nil {
		return nil, err
	}
	for _, entry := range rules {
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".md") {
			paths = append(paths, layout.Rule(entry.Name()))
		}
	}
	skills, err := dreamReadDir(filepath.Join(r.cfg.WorkDir, filepath.FromSlash(layout.SkillsDir())))
	if err != nil {
		return nil, err
	}
	for _, entry := range skills {
		rel := layout.Skill(entry.Name())
		info, err := os.Lstat(filepath.Join(r.cfg.WorkDir, filepath.FromSlash(rel)))
		if entry.IsDir() && err == nil && info.Mode().IsRegular() {
			paths = append(paths, rel)
		}
	}
	slices.Sort(paths)
	return paths, nil
}

func dreamReadDir(dir string) ([]os.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, domain.Error(err, "read directory failed", slog.String("dir", dir))
	}
	return entries, nil
}

func dreamRulesDescribe(content string, rule bool) string {
	doc, err := frontmatter.Parse([]byte(content))
	if err != nil {
		doc = frontmatter.Document{Body: content}
	}
	description := doc.Summary()
	if rule && len(doc.AppliesTo) > 0 {
		description += " [applies_to: " + strings.Join(doc.AppliesTo, ", ") + "]"
	}
	return description
}

func (r *Runner) dreamRulesSelect(ctx context.Context, x *run, header string, catalogue dreamRulesCatalogue, batch dreamRulesBatch) ([]string, error) {
	if len(catalogue.paths) == 0 {
		return nil, nil
	}
	answer, err := x.ask(ctx, dreamRulesSelectPrompt, ParamFidelityModel, header+"CATALOGUE:\n"+catalogue.text+"NOTES:\n"+batch.text)
	if err != nil {
		return nil, err
	}

	var chosen []string
	for line := range strings.Lines(answer) {
		line = strings.TrimSpace(line)
		if slices.Contains(catalogue.paths, line) && !slices.Contains(chosen, line) {
			chosen = append(chosen, line)
		}
	}
	return chosen[:min(len(chosen), dreamRulesSelectMax)], nil
}

func (r *Runner) dreamRulesJudge(ctx context.Context, x *run, verdicts []lift.Verdict, skip map[int]bool) (map[int]string, error) {
	var input strings.Builder
	judged := map[int]bool{}
	numbers := map[int]int{}
	for i, verdict := range verdicts {
		if verdict.Decision == lift.DecisionReject || skip[i] {
			continue
		}
		number := len(judged) + 1
		section, err := r.dreamRulesJudgeOp(number, verdict.Op)
		if err != nil {
			return nil, err
		}
		judged[number] = true
		numbers[number] = i
		input.WriteString(section)
	}
	if len(judged) == 0 {
		return map[int]string{}, nil
	}

	answer, err := x.ask(ctx, dreamRulesJudgePrompt, ParamFidelityModel, input.String())
	if err != nil {
		return nil, err
	}
	lines, err := dreamJudgeBlocked(answer, judged)
	if err != nil {
		return nil, err
	}
	blocked := make(map[int]string, len(lines))
	for number, line := range lines {
		blocked[numbers[number]] = line
	}
	return blocked, nil
}

func (r *Runner) dreamRulesJudgeOp(number int, op lift.Op) (string, error) {
	old, err := r.dreamReadNote(op.Target)
	if errors.Is(err, os.ErrNotExist) {
		old, err = "", nil
	}
	if err != nil {
		return "", err
	}

	var section strings.Builder
	section.WriteString("OPERATION " + strconv.Itoa(number) + ": " + string(op.Kind) + " " + op.Target + "\nOLD:\n" + old)
	if old != "" && !strings.HasSuffix(old, "\n") {
		section.WriteString("\n")
	}
	if op.Kind != lift.KindCovered {
		section.WriteString("NEW:\n" + string(op.Content))
		if !strings.HasSuffix(string(op.Content), "\n") {
			section.WriteString("\n")
		}
	}
	section.WriteString("NOTES:\n")
	var shown []string
	for _, note := range slices.Concat(op.Sources, op.Covers) {
		if slices.Contains(shown, note) {
			continue
		}
		shown = append(shown, note)
		content, err := r.dreamReadNote(note)
		if err != nil {
			return "", err
		}
		section.WriteString(dreamFileSection(note, content))
	}
	section.WriteString("ARCHIVE: " + strings.Join(op.Covers, ", ") + "\n")
	return section.String(), nil
}

func (r *Runner) dreamRulesSettle(ctx context.Context, x *run, chunkOps dreamRulesChunkOps, out *dreamRulesOutcome) error {
	for i, verdict := range chunkOps.verdicts {
		op := verdict.Op
		switch {
		case verdict.Decision == lift.DecisionReject:
			out.Rejected = append(out.Rejected, dreamRulesReason{Target: op.Target, Reason: verdict.Reason})
		case chunkOps.skip[i]:
			continue
		case chunkOps.blocked[i] != "":
			out.Blocked = append(out.Blocked, dreamRulesReason{Target: op.Target, Reason: chunkOps.blocked[i]})
		case verdict.Decision == lift.DecisionReview:
			if err := r.dreamRulesReview(ctx, x, verdict, out); err != nil {
				return err
			}
		default:
			if err := r.dreamRulesApply(ctx, x, verdict, out); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *Runner) dreamRulesFix(ctx context.Context, x *run, chunkOps dreamRulesChunkOps) error {
	used := map[string]bool{}
	for i, verdict := range chunkOps.verdicts {
		if verdict.Decision == lift.DecisionReject || chunkOps.skip[i] || chunkOps.blocked[i] != "" {
			continue
		}
		for _, cover := range verdict.Op.Covers {
			used[cover] = true
		}
	}

	for _, i := range slices.Sorted(maps.Keys(chunkOps.blocked)) {
		fixed, err := r.dreamRulesFixOne(ctx, x, chunkOps, i, used)
		if err != nil {
			return err
		}
		if fixed {
			x.count("rules_fixed", 1)
		}
	}
	return nil
}

func (r *Runner) dreamRulesFixOne(ctx context.Context, x *run, chunkOps dreamRulesChunkOps, i int, used map[string]bool) (bool, error) {
	corrected, ok, err := r.dreamRulesFixOp(ctx, x, chunkOps.verdicts[i].Op, chunkOps.blocked[i])
	if err != nil || !ok {
		return false, err
	}
	verdict := lift.Decide([]lift.Op{corrected}, chunkOps.facts)[0]
	if verdict.Decision == lift.DecisionReject || slices.ContainsFunc(corrected.Covers, func(cover string) bool { return used[cover] }) {
		return false, nil
	}

	again, err := r.dreamRulesJudge(ctx, x, []lift.Verdict{verdict}, nil)
	if err != nil {
		return false, err
	}
	if line, isBlocked := again[0]; isBlocked {
		chunkOps.blocked[i] = line
		return false, nil
	}
	chunkOps.verdicts[i] = verdict
	delete(chunkOps.blocked, i)
	for _, cover := range corrected.Covers {
		used[cover] = true
	}
	return true, nil
}

func (r *Runner) dreamRulesFixOp(ctx context.Context, x *run, op lift.Op, objection string) (lift.Op, bool, error) {
	input, err := r.dreamRulesFixInput(op, objection)
	if err != nil {
		return lift.Op{}, false, err
	}
	answer, err := x.ask(ctx, dreamRulesFixPrompt, ParamSynthModel, input)
	if err != nil {
		return lift.Op{}, false, err
	}
	ops, parseErr := lift.Parse(strings.NewReader(answer))
	if parseErr == nil && len(ops) == 1 && ops[0].Target == op.Target {
		return ops[0], true, nil
	}
	return lift.Op{}, false, nil
}

func (r *Runner) dreamRulesFixInput(op lift.Op, objection string) (string, error) {
	old, err := r.dreamReadNote(op.Target)
	if errors.Is(err, os.ErrNotExist) {
		old, err = "", nil
	}
	if err != nil {
		return "", err
	}

	var input strings.Builder
	input.WriteString("OPERATION:\n" + lift.Format(op) + "OBJECTION:\n" + objection + "\nOLD:\n" + old)
	if old != "" && !strings.HasSuffix(old, "\n") {
		input.WriteString("\n")
	}
	input.WriteString("NOTES:\n")
	var shown []string
	for _, note := range slices.Concat(op.Sources, op.Covers) {
		if slices.Contains(shown, note) {
			continue
		}
		shown = append(shown, note)
		content, err := r.dreamReadNote(note)
		if err != nil {
			return "", err
		}
		input.WriteString(dreamFileSection(note, content))
	}
	return input.String(), nil
}

func (r *Runner) dreamRulesReview(ctx context.Context, x *run, verdict lift.Verdict, out *dreamRulesOutcome) error {
	op := verdict.Op
	reason := dreamRulesReviewReasonLoads
	if verdict.Reason == lift.ReasonLostPaths {
		reason = dreamRulesReviewReasonLost
	}
	base := pipeline.BaseAbsent
	current, err := r.dreamReadNote(op.Target)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err == nil {
		base = pipeline.ContentSHA256([]byte(current))
	}

	refused, err := r.dreamCreateProposal(ctx, x, reason, []pipeline.File{{TargetPath: op.Target, Content: string(op.Content), BaseSHA256: &base}})
	if err != nil {
		return err
	}
	if refused != "" {
		out.Rejected = append(out.Rejected, dreamRulesReason{Target: op.Target, Reason: refused})
		return nil
	}
	out.Review = append(out.Review, op.Target)
	return nil
}

func (r *Runner) dreamCreateProposal(ctx context.Context, x *run, reason string, files []pipeline.File) (string, error) {
	reason = truncateRunes(reason, pipeline.MaxReasonLen)
	for i := range files {
		files[i].Note = truncateRunes(files[i].Note, pipeline.MaxNoteLen)
	}
	created, err := r.deps.Pipeline.Create(ctx, client.CreateRequest{SourceFlow: dreamRulesSourceFlow, SourceRun: x.id, Reason: reason, Files: files})
	if err == nil {
		x.proposals = append(x.proposals, notify.Proposal{Kind: string(created.Kind), Name: created.Name, Reason: reason})
		return "", nil
	}

	var upstream *domain.UpstreamError
	refused := errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrValidation)
	if !refused || !errors.As(err, &upstream) {
		return "", domain.WrapError(err, slog.String("target", files[0].TargetPath))
	}
	cause, _, _ := strings.Cut(strings.TrimSpace(upstream.Body), "\n")
	return "review refused: " + cause, nil
}

func (r *Runner) dreamRulesApply(ctx context.Context, x *run, verdict lift.Verdict, out *dreamRulesOutcome) error {
	op := verdict.Op
	message := "dream: rule " + op.Target
	if op.Kind == lift.KindCovered {
		message = "dream: covered by " + op.Target
	}

	var applied lift.Applied
	var sha string
	err := gitutil.WithFileLock(r.cfg.Lock, func() error {
		var err error
		applied, err = lift.Apply(lift.ApplyOptions{WorkDir: r.cfg.WorkDir, RunID: x.id, Now: time.Now(), Earlier: x.replaced}, op)
		if err == nil && len(applied.Paths) > 0 {
			sha, err = workrepo.CommitPaths(ctx, r.cfg.WorkDir, message, applied.Paths)
		}
		if err == nil {
			return nil
		}
		return r.dreamAbort(ctx, err)
	})
	if err != nil {
		return domain.WrapError(err, slog.String("target", op.Target))
	}
	if sha == "" {
		return nil
	}

	err = r.recordChange(ctx, x, client.CreateChangeRequest{
		Kind:      changes.KindLifted,
		Reason:    verdict.Reason,
		Summary:   dreamRulesSummary(op, applied.Paths),
		Paths:     applied.Paths,
		CommitSHA: sha,
	})
	if err != nil {
		return err
	}
	x.replaced = append(x.replaced, applied.Replaced...)
	if op.Kind == lift.KindCovered {
		out.Covered = append(out.Covered, op.Target)
	} else {
		out.Written = append(out.Written, op.Target)
	}
	out.archived += len(op.Covers)
	return nil
}

func dreamRulesSummary(op lift.Op, paths []string) string {
	noun := "notes"
	if len(op.Covers) == 1 {
		noun = "note"
	}
	archived := fmt.Sprintf("archived %d %s", len(op.Covers), noun)
	switch {
	case op.Kind == lift.KindCovered, len(op.Covers) > 0 && !slices.Contains(paths, op.Target):
		return archived + " covered by " + op.Target
	case len(op.Covers) > 0:
		return "wrote " + op.Target + ", " + archived
	}
	return "wrote " + op.Target
}

func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

func (r *Runner) dreamStepFailed(ctx context.Context, x *run, name string, cause error) error {
	err := x.step(ctx, name, func(context.Context) (string, error) { return "", cause })
	if err != nil && ctx.Err() != nil {
		return domain.Error(ctx.Err(), "dream cancelled")
	}
	return nil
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
