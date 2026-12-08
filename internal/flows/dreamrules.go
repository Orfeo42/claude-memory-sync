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
	"claude-memory-sync/internal/lift"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/topics"
	"claude-memory-sync/internal/workrepo"
)

const (
	dreamRulesSelectPrompt = "dream-rules-select"
	dreamRulesPrompt       = "dream-rules"
	dreamRulesJudgePrompt  = "dream-rules-judge"
	dreamRulesScanStep     = "rules:scan"
	dreamRulesChunkSize    = 20
	dreamRulesSelectMax    = 5
	dreamRulesRulesDir     = "global/rules"
	dreamRulesSkillsDir    = "global/skills"
	dreamRulesSkillFile    = "SKILL.md"
	dreamRulesSourceFlow   = "dream"
)

type dreamRulesWork struct {
	order []string
	notes map[string][]string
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
	Blocked  []dreamRulesReason `json:"blocked"`
	Rejected []dreamRulesReason `json:"rejected"`
	archived int
}

func (r *Runner) dreamRules(ctx context.Context, x *run, head string) (int, error) {
	before := x.failed
	work, err := r.dreamRulesScan(ctx, head)
	if err != nil {
		if stepErr := r.dreamStepFailed(ctx, x, dreamRulesScanStep, err); stepErr != nil {
			return 0, stepErr
		}
		return x.failed - before, nil
	}
	for _, slug := range work.order {
		err := x.step(ctx, "rules:"+slug, func(ctx context.Context) (string, error) {
			return r.dreamRulesTopic(ctx, x, slug, work.notes[slug])
		})
		if err != nil && ctx.Err() != nil {
			return 0, domain.Error(ctx.Err(), "dream cancelled")
		}
	}
	return x.failed - before, nil
}

func (r *Runner) dreamRulesScan(ctx context.Context, head string) (dreamRulesWork, error) {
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

	work := dreamRulesWork{notes: map[string][]string{}}
	taken := map[string]bool{}
	for _, slug := range slices.Sorted(maps.Keys(known)) {
		due, err := r.dreamDueNotes(known[slug], changed, marker == "")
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

func (r *Runner) dreamRulesTopic(ctx context.Context, x *run, slug string, notes []string) (string, error) {
	out := dreamRulesOutcome{Written: []string{}, Covered: []string{}, Review: []string{}, Blocked: []dreamRulesReason{}, Rejected: []dreamRulesReason{}}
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
	x.count("rules_blocked", len(out.Blocked))
	x.count("rules_rejected", len(out.Rejected))

	encoded, err := json.Marshal(out)
	if err != nil {
		return "", errors.Join(runErr, domain.Error(err, "encode dream rules result failed"))
	}
	return string(encoded), runErr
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
	verdicts, err := r.dreamRulesDecide(ctx, ops, batch)
	if err != nil {
		return err
	}
	blocked, err := r.dreamRulesJudge(ctx, x, verdicts)
	if err != nil {
		return err
	}
	return r.dreamRulesSettle(ctx, x, verdicts, blocked, out)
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
	ops, err := lift.Parse(strings.NewReader(text))
	if err != nil {
		return nil, domain.Error(err, "parse dream rules plan failed", slog.String("topic", slug))
	}
	return ops, nil
}

func (r *Runner) dreamRulesDecide(ctx context.Context, ops []lift.Op, batch dreamRulesBatch) ([]lift.Verdict, error) {
	raw, err := r.deps.Settings.Param(ctx, ParamDreamRuleChangeMaxPercent)
	if err != nil {
		return nil, domain.WrapError(err, slog.String("param", ParamDreamRuleChangeMaxPercent))
	}
	percent, err := strconv.Atoi(raw)
	if err != nil {
		return nil, domain.Error(domain.ErrValidation, "dream_rule_change_max_percent is not an integer", slog.String("value", raw))
	}
	notes := map[string]bool{}
	for _, note := range batch.paths {
		notes[note] = true
	}
	return lift.Decide(ops, lift.Facts{WorkDir: r.cfg.WorkDir, Notes: notes, MaxChangePercent: percent}), nil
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
		text.WriteString(file + " — " + dreamRulesDescribe(content, strings.HasPrefix(file, dreamRulesRulesDir+"/")) + "\n")
	}
	return dreamRulesCatalogue{paths: paths, text: text.String()}, nil
}

func (r *Runner) dreamRulesPaths() ([]string, error) {
	var paths []string
	rules, err := dreamReadDir(filepath.Join(r.cfg.WorkDir, filepath.FromSlash(dreamRulesRulesDir)))
	if err != nil {
		return nil, err
	}
	for _, entry := range rules {
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".md") {
			paths = append(paths, dreamRulesRulesDir+"/"+entry.Name())
		}
	}
	skills, err := dreamReadDir(filepath.Join(r.cfg.WorkDir, filepath.FromSlash(dreamRulesSkillsDir)))
	if err != nil {
		return nil, err
	}
	for _, entry := range skills {
		rel := dreamRulesSkillsDir + "/" + entry.Name() + "/" + dreamRulesSkillFile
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
	description := doc.Description
	if description == "" {
		for line := range strings.Lines(doc.Body) {
			if strings.HasPrefix(line, "#") {
				description = strings.TrimLeft(line, "#")
				break
			}
		}
	}
	description = strings.Join(strings.Fields(description), " ")
	if rule && len(doc.Paths) > 0 {
		description += " [paths: " + strings.Join(doc.Paths, ", ") + "]"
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

func (r *Runner) dreamRulesJudge(ctx context.Context, x *run, verdicts []lift.Verdict) (map[int]string, error) {
	var input strings.Builder
	judged := map[int]bool{}
	numbers := map[int]int{}
	for i, verdict := range verdicts {
		if verdict.Decision == lift.DecisionReject {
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

func (r *Runner) dreamRulesSettle(ctx context.Context, x *run, verdicts []lift.Verdict, blocked map[int]string, out *dreamRulesOutcome) error {
	for i, verdict := range verdicts {
		op := verdict.Op
		switch {
		case verdict.Decision == lift.DecisionReject:
			out.Rejected = append(out.Rejected, dreamRulesReason{Target: op.Target, Reason: verdict.Reason})
		case blocked[i] != "":
			out.Blocked = append(out.Blocked, dreamRulesReason{Target: op.Target, Reason: blocked[i]})
		case verdict.Decision == lift.DecisionReview:
			if err := r.dreamRulesReview(ctx, x, op, out); err != nil {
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

func (r *Runner) dreamRulesReview(ctx context.Context, x *run, op lift.Op, out *dreamRulesOutcome) error {
	_, err := r.deps.Pipeline.Create(ctx, client.CreateRequest{
		SourceFlow: dreamRulesSourceFlow,
		SourceRun:  x.id,
		Files:      []pipeline.File{{TargetPath: op.Target, Content: string(op.Content)}},
	})
	if err == nil {
		out.Review = append(out.Review, op.Target)
		return nil
	}

	var upstream *domain.UpstreamError
	refused := errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrValidation)
	if !refused || !errors.As(err, &upstream) {
		return domain.WrapError(err, slog.String("target", op.Target))
	}
	cause, _, _ := strings.Cut(strings.TrimSpace(upstream.Body), "\n")
	out.Rejected = append(out.Rejected, dreamRulesReason{Target: op.Target, Reason: "review refused: " + cause})
	return nil
}

func (r *Runner) dreamRulesApply(ctx context.Context, x *run, verdict lift.Verdict, out *dreamRulesOutcome) error {
	op := verdict.Op
	message := "dream: rule " + op.Target
	if op.Kind == lift.KindCovered {
		message = "dream: covered by " + op.Target
	}

	var paths []string
	var sha string
	err := gitutil.WithFileLock(r.cfg.Lock, func() error {
		var err error
		paths, err = lift.Apply(lift.ApplyOptions{WorkDir: r.cfg.WorkDir, RunID: x.id, Now: time.Now()}, op)
		if err == nil && len(paths) > 0 {
			sha, err = workrepo.CommitPaths(ctx, r.cfg.WorkDir, message, paths)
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

	err = r.dreamRecord(ctx, x, client.CreateChangeRequest{
		Kind:      changes.KindLifted,
		Reason:    verdict.Reason,
		Summary:   dreamRulesSummary(op, paths),
		Paths:     paths,
		CommitSHA: sha,
	})
	if err != nil {
		return err
	}
	if op.Kind == lift.KindCovered {
		out.Covered = append(out.Covered, op.Target)
	} else {
		out.Written = append(out.Written, op.Target)
	}
	out.archived += len(op.Covers)
	return nil
}

func dreamRulesSummary(op lift.Op, paths []string) string {
	archived := fmt.Sprintf("archived %d notes", len(op.Covers))
	switch {
	case op.Kind == lift.KindCovered, len(op.Covers) > 0 && !slices.Contains(paths, op.Target):
		return archived + " covered by " + op.Target
	case len(op.Covers) > 0:
		return "wrote " + op.Target + ", " + archived
	}
	return "wrote " + op.Target
}
