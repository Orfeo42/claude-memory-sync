package flows

import (
	"cmp"
	"context"
	"io/fs"
	"log/slog"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/dream"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/skillreview"
	"claude-memory-sync/internal/usage"
)

const (
	dreamSkillsReviewStep     = "skills:review"
	dreamSkillsReviewPrompt   = "dream-skills-review"
	dreamSkillsRewritePrompt  = "dream-skills-rewrite"
	dreamSkillsJudgePrompt    = "dream-skills-judge"
	dreamSkillsMaxCandidates  = 5
	dreamSkillsMinSkills      = 2
	dreamSkillsUsageDays      = 90
	dreamSkillsHoursPerDay    = 24
	dreamSkillsBlockPrefix    = "BLOCK:"
	dreamSkillsDateLayout     = "2006-01-02"
	dreamSkillsNothingToCheck = "nothing to review"
)

const errDreamSkillsJudge = flowError("dream skills judge answer is neither OK nor BLOCK")

func (r *Runner) dreamSkills(ctx context.Context, x *run) error {
	statePath := filepath.Join(filepath.Dir(r.cfg.Lock), dream.SkillsReviewFile)
	now := time.Now()

	skipped, err := r.dreamSkillsSkipped(ctx, statePath, now)
	if err != nil {
		return r.dreamStepFailed(ctx, x, dreamSkillsReviewStep, err)
	}
	if skipped != "" {
		return dreamSkillsCancelled(ctx, x.mark(ctx, dreamSkillsReviewStep, skipped))
	}

	var facts skillreview.Facts
	var accepted []skillreview.Candidate
	err = x.step(ctx, dreamSkillsReviewStep, func(ctx context.Context) (string, error) {
		var out string
		var err error
		facts, accepted, out, err = r.dreamSkillsPlan(ctx, x, now)
		if err != nil {
			return "", err
		}
		return out, dream.SaveSkillsReview(statePath, now)
	})
	if err != nil {
		return dreamSkillsCancelled(ctx, err)
	}

	for _, c := range accepted {
		err := x.step(ctx, stepSkillsPrefix+string(c.Action)+":"+c.Skills[0], func(ctx context.Context) (string, error) {
			return r.dreamSkillsCandidate(ctx, x, c, facts)
		})
		if err != nil {
			if cancelled := dreamSkillsCancelled(ctx, err); cancelled != nil {
				return cancelled
			}
		}
	}
	return nil
}

func (r *Runner) dreamSkillsSkipped(ctx context.Context, statePath string, now time.Time) (string, error) {
	last, err := dream.LoadSkillsReview(statePath)
	if err != nil {
		return "", err
	}
	raw, err := r.deps.Settings.Param(ctx, ParamSkillReviewDays)
	if err != nil {
		return "", domain.WrapError(err, slog.String("param", ParamSkillReviewDays))
	}
	days, err := strconv.Atoi(raw)
	if err != nil {
		return "", domain.Error(domain.ErrValidation, "skill_review_days is not an integer", slog.String("value", raw))
	}
	next := last.Add(time.Duration(days) * dreamSkillsHoursPerDay * time.Hour)
	if !now.Before(next) {
		return "", nil
	}
	return "last review " + last.UTC().Format(dreamSkillsDateLayout) + "; next after " + next.UTC().Format(dreamSkillsDateLayout), nil
}

func dreamSkillsCancelled(ctx context.Context, err error) error {
	if err != nil && ctx.Err() != nil {
		return domain.Error(ctx.Err(), "dream cancelled")
	}
	return nil
}

func (r *Runner) dreamSkillsPlan(ctx context.Context, x *run, now time.Time) (skillreview.Facts, []skillreview.Candidate, string, error) {
	facts, err := r.dreamSkillsFacts(ctx, now)
	if err != nil {
		return skillreview.Facts{}, nil, "", err
	}
	if len(facts.Skills) < dreamSkillsMinSkills {
		return facts, nil, dreamSkillsNothingToCheck, nil
	}

	list := make([]skillreview.Skill, 0, len(facts.Skills))
	for _, skill := range facts.Skills {
		list = append(list, skill)
	}
	input := "SKILLS:\n" + skillreview.Catalogue(list)

	text, err := x.ask(ctx, dreamSkillsReviewPrompt, ParamSynthModel, input)
	if err != nil {
		return skillreview.Facts{}, nil, "", err
	}
	candidates, parseErr := skillreview.ParsePlan(strings.NewReader(text))
	if parseErr != nil {
		x.count("skills_plan_retries", 1)
		text, err = x.ask(ctx, dreamSkillsReviewPrompt, ParamSynthModel, input+dreamRulesRetryNote+parseErr.Error()+dreamRulesRetryTail)
		if err != nil {
			return skillreview.Facts{}, nil, "", err
		}
		candidates, err = skillreview.ParsePlan(strings.NewReader(text))
		if err != nil {
			return skillreview.Facts{}, nil, "", domain.Error(err, "parse dream skills plan failed")
		}
	}

	var out strings.Builder
	var accepted []skillreview.Candidate
	for _, checked := range skillreview.Check(candidates, facts) {
		c := checked.Candidate
		out.WriteString(string(c.Action) + " " + strings.Join(c.Skills, ", ") + ": ")
		if checked.Reason == "" {
			out.WriteString("accepted\n")
			accepted = append(accepted, c)
			continue
		}
		out.WriteString("rejected: " + checked.Reason + "\n")
		x.count("skills_rejected", 1)
	}
	return facts, accepted, out.String(), nil
}

func (r *Runner) dreamSkillsFacts(ctx context.Context, now time.Time) (skillreview.Facts, error) {
	paths, err := r.dreamRulesPaths()
	if err != nil {
		return skillreview.Facts{}, err
	}
	waiting, err := r.dreamRulesWaitingTargets(ctx)
	if err != nil {
		return skillreview.Facts{}, err
	}
	totals, err := usage.Load(ctx, r.cfg.ReposDir, r.cfg.Converter, now, dreamSkillsUsageDays)
	if err != nil {
		return skillreview.Facts{}, err
	}

	facts := skillreview.Facts{
		Skills:        map[string]skillreview.Skill{},
		UsageCovered:  totals.Covers(now, dreamSkillsUsageDays),
		MaxCandidates: dreamSkillsMaxCandidates,
	}
	for _, rel := range paths {
		place := layout.Classify(rel)
		if place.Kind != layout.KindSkill || strings.HasPrefix(place.Name, ".") {
			continue
		}
		name := place.Name
		content, err := r.dreamReadNote(rel)
		if err != nil {
			return skillreview.Facts{}, err
		}
		extra, err := r.dreamSkillsExtraFiles(name)
		if err != nil {
			return skillreview.Facts{}, err
		}
		facts.Skills[name] = skillreview.Skill{
			Name:       name,
			Content:    []byte(content),
			ExtraFiles: extra,
			Uses:       totals.Paths[rel].Uses,
			AgeDays:    r.dreamSkillsAge(ctx, rel, now),
			Pending:    waiting[skillreview.Target(name)],
		}
	}
	return facts, nil
}

func (r *Runner) dreamSkillsExtraFiles(name string) (int, error) {
	dir := filepath.Join(r.cfg.WorkDir, filepath.FromSlash(layout.SkillDir(name)))
	count := 0
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type().IsRegular() && path != filepath.Join(dir, layout.SkillFileName()) {
			count++
		}
		return nil
	})
	if err != nil {
		return 0, domain.Error(err, "walk skill directory failed", slog.String("skill", name))
	}
	return count, nil
}

func (r *Runner) dreamSkillsAge(ctx context.Context, rel string, now time.Time) int {
	out, err := gitutil.RunOutput(ctx, r.cfg.WorkDir, "log", "--diff-filter=A", "--follow", "--format=%ct", "--", rel)
	if err != nil || out == "" {
		return 0
	}
	lines := strings.Split(out, "\n")
	added, err := strconv.ParseInt(strings.TrimSpace(lines[len(lines)-1]), 10, 64)
	if err != nil {
		return 0
	}
	return int(now.Sub(time.Unix(added, 0)).Hours() / dreamSkillsHoursPerDay)
}

func (r *Runner) dreamSkillsCandidate(ctx context.Context, x *run, c skillreview.Candidate, facts skillreview.Facts) (string, error) {
	var written []skillreview.File
	if c.Action != skillreview.ActionRetire {
		var err error
		written, err = r.dreamSkillsRewrite(ctx, x, c, facts)
		if err != nil {
			return "", err
		}
	}

	change, reason := skillreview.Resolve(c, written, facts)
	if reason != "" {
		x.count("skills_rejected", 1)
		return "rejected: " + reason, nil
	}

	blocked, err := r.dreamSkillsJudge(ctx, x, c, change, facts)
	if err != nil {
		return "", err
	}
	if blocked != "" {
		x.count("skills_blocked", 1)
		return "blocked: " + blocked, nil
	}

	refused, err := r.dreamCreateProposal(ctx, x, skillreview.Reason(c), dreamSkillsFiles(c, change, facts))
	if err != nil {
		return "", err
	}
	if refused != "" {
		x.count("skills_rejected", 1)
		return "rejected: " + refused, nil
	}
	x.count("skills_proposed", 1)
	if c.Action == skillreview.ActionGeneralise && change.Write[0].Name != c.Skills[0] {
		return "proposed: generalise " + c.Skills[0] + " as " + change.Write[0].Name, nil
	}
	return "proposed: " + string(c.Action) + " " + strings.Join(c.Skills, ", "), nil
}

func (r *Runner) dreamSkillsRewrite(ctx context.Context, x *run, c skillreview.Candidate, facts skillreview.Facts) ([]skillreview.File, error) {
	var input strings.Builder
	input.WriteString("ACTION: " + string(c.Action) + "\nREASON: " + c.Reason + "\n")
	if c.Action == skillreview.ActionMerge {
		input.WriteString("KEEP: " + c.Skills[0] + "\n")
	}
	for _, name := range c.Skills {
		input.WriteString(dreamFileSection(skillreview.Target(name), string(facts.Skills[name].Content)))
	}

	text, err := x.ask(ctx, dreamSkillsRewritePrompt, ParamSynthModel, input.String())
	if err != nil {
		return nil, err
	}
	written, err := skillreview.ParseRewrite(strings.NewReader(text))
	if err != nil {
		return nil, domain.Error(err, "parse dream skills rewrite failed", slog.String("skill", c.Skills[0]))
	}
	return written, nil
}

func dreamSkillsFiles(c skillreview.Candidate, change skillreview.Change, facts skillreview.Facts) []pipeline.File {
	notes := skillreview.Notes(c, change)
	files := make([]pipeline.File, 0, len(change.Write)+len(change.Delete))
	lead := c.Skills[0]
	if len(change.Write) > 0 && !slices.ContainsFunc(change.Write, func(file skillreview.File) bool { return file.Name == lead }) {
		lead = change.Write[0].Name
	}
	for _, first := range []bool{true, false} {
		for _, file := range change.Write {
			if (file.Name == lead) != first {
				continue
			}
			base := pipeline.BaseAbsent
			if current, exists := facts.Skills[file.Name]; exists {
				base = pipeline.ContentSHA256(current.Content)
			}
			files = append(files, pipeline.File{TargetPath: skillreview.Target(file.Name), Content: string(file.Content), BaseSHA256: &base, Note: notes[file.Name]})
		}
	}
	for _, name := range change.Delete {
		base := pipeline.ContentSHA256(facts.Skills[name].Content)
		files = append(files, pipeline.File{TargetPath: skillreview.Target(name), Delete: true, BaseSHA256: &base, Note: notes[name]})
	}
	return files
}

func (r *Runner) dreamSkillsJudge(ctx context.Context, x *run, c skillreview.Candidate, change skillreview.Change, facts skillreview.Facts) (string, error) {
	var input strings.Builder
	input.WriteString("ACTION: " + string(c.Action) + "\nREASON: " + c.Reason + "\nORIGINAL:\n")
	for _, name := range c.Skills {
		input.WriteString(dreamFileSection(skillreview.Target(name), string(facts.Skills[name].Content)))
		if c.Action == skillreview.ActionRetire {
			input.WriteString("USES: " + strconv.Itoa(facts.Skills[name].Uses) + "\nAGE_DAYS: " + strconv.Itoa(facts.Skills[name].AgeDays) + "\n")
		}
	}
	input.WriteString("RESULT:\n")
	for _, file := range change.Write {
		input.WriteString(dreamFileSection(skillreview.Target(file.Name), string(file.Content)))
	}
	for _, name := range change.Delete {
		input.WriteString("DELETED: " + skillreview.Target(name) + "\n")
	}

	answer, err := x.ask(ctx, dreamSkillsJudgePrompt, ParamFidelityModel, input.String())
	if err != nil {
		return "", err
	}
	answer = strings.TrimSpace(answer)
	if answer == dreamJudgeOK {
		return "", nil
	}
	reason, found := strings.CutPrefix(answer, dreamSkillsBlockPrefix)
	if !found || strings.Contains(answer, "\n") {
		return "", domain.Error(errDreamSkillsJudge, "dream skills judge answer not understood", slog.String("skill", c.Skills[0]))
	}
	return cmp.Or(strings.TrimSpace(reason), "no reason given"), nil
}
