package flows

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"time"

	"claude-memory-sync/internal/corrections"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/habits"
	"claude-memory-sync/internal/notify"
)

const (
	habitsReviewPrompt = "habits-review"
	habitsDefinePrompt = "habits-define"

	habitsReviewRuns        = 3
	habitsReviewMinRuns     = 2
	habitsReviewMinCases    = 5
	habitsReviewMinSessions = 3
	habitsReviewPageSize    = 500
)

type reviewWork struct {
	until       time.Time
	habits      []habits.Habit
	suggestions []habits.Suggestion
	counted     []habits.Case
	moved       []habits.Case
}

type reviewCollected struct {
	Cases    int `json:"cases"`
	Moved    int `json:"moved"`
	Sessions int `json:"sessions"`
}

func (r *Runner) habitsReview(ctx context.Context, x *run) error {
	x.count("cases_read", 0)
	x.count("cases_moved", 0)
	x.count("habits_suggested", 0)
	x.count("definitions_suggested", 0)

	var work reviewWork
	err := x.step(ctx, stepCollect, func(ctx context.Context) (string, error) {
		var err error
		work, err = r.reviewCollect(ctx)
		if err != nil {
			return "", err
		}
		x.count("cases_read", len(work.counted))
		x.count("cases_moved", len(work.moved))
		out, err := json.Marshal(reviewCollected{Cases: len(work.counted), Moved: len(work.moved), Sessions: corrections.SessionCount(work.counted)})
		if err != nil {
			return "", domain.Error(err, "encode habit review plan failed")
		}
		return string(out), nil
	})
	if err != nil {
		return err
	}

	found, err := r.reviewFind(ctx, x, work)
	if err != nil {
		return err
	}
	definitions, err := r.reviewDefine(ctx, x, work)
	if err != nil {
		return err
	}
	return r.reviewSave(ctx, x, work.until, slices.Concat(found, definitions))
}

func (r *Runner) reviewCollect(ctx context.Context) (reviewWork, error) {
	state, err := r.deps.Habits.HabitReviewState(ctx)
	if err != nil {
		return reviewWork{}, domain.WrapError(err)
	}
	list, err := r.deps.Habits.ListHabits(ctx)
	if err != nil {
		return reviewWork{}, domain.WrapError(err)
	}
	suggestions, err := r.deps.Habits.ListHabitSuggestions(ctx, "")
	if err != nil {
		return reviewWork{}, domain.WrapError(err)
	}
	cases, err := r.reviewCases(ctx, habits.CaseFilter{ChangedAfter: state.LastUntil, ChangedUntil: &state.Now, Limit: habitsReviewPageSize})
	if err != nil {
		return reviewWork{}, err
	}

	work := reviewWork{until: state.Now, habits: list, suggestions: suggestions}
	for _, item := range cases {
		if item.Verdict == habits.VerdictCounted {
			work.counted = append(work.counted, item)
		}
		if corrections.Moved(item, state.LastUntil, state.Now) {
			work.moved = append(work.moved, item)
		}
	}
	return work, nil
}

func (r *Runner) reviewCases(ctx context.Context, filter habits.CaseFilter) ([]habits.Case, error) {
	var cases []habits.Case
	for {
		page, err := r.deps.Habits.ListCases(ctx, filter)
		if err != nil {
			return nil, domain.WrapError(err)
		}
		cases = append(cases, page...)
		if len(page) < filter.Limit {
			break
		}
		last := page[len(page)-1]
		filter.Before = &habits.CaseCursor{At: last.At, ID: last.ID}
	}
	slices.Reverse(cases)
	return cases, nil
}

func (r *Runner) reviewFind(ctx context.Context, x *run, work reviewWork) ([]habits.NewSuggestion, error) {
	if len(work.counted) < habitsReviewMinCases || corrections.SessionCount(work.counted) < habitsReviewMinSessions {
		reason := "fewer than " + strconv.Itoa(habitsReviewMinCases) + " corrections from " + strconv.Itoa(habitsReviewMinSessions) + " sessions"
		return nil, x.mark(ctx, stepFindPrefix+"1", reason)
	}
	schema, err := corrections.PatternSchema(len(work.counted))
	if err != nil {
		return nil, err
	}

	answers := make([][]corrections.Pattern, habitsReviewRuns)
	answered := 0
	for i, input := range corrections.ReviewInputs(work.habits, work.suggestions, work.counted) {
		var patterns []corrections.Pattern
		err := x.step(ctx, stepFindPrefix+strconv.Itoa(i+1), func(ctx context.Context) (string, error) {
			answer, err := x.askSchema(ctx, habitsReviewPrompt, ParamHabitsReviewModel, input, schema)
			if err != nil {
				return "", err
			}
			patterns, err = corrections.ParsePatterns(answer, len(work.counted))
			if err != nil {
				return "", err
			}
			return `{"patterns":` + strconv.Itoa(len(patterns)) + `}`, nil
		})
		if ctx.Err() != nil {
			return nil, domain.Error(ctx.Err(), "habit review cancelled")
		}
		if err == nil {
			answers[i] = patterns
			answered++
		}
	}
	if answered < habitsReviewMinRuns {
		return nil, domain.Error(domain.ErrUpstream, "too few habit review calls gave an answer; the same corrections are read again next run")
	}

	var found []habits.NewSuggestion
	err = x.step(ctx, stepCompare, func(context.Context) (string, error) {
		found = corrections.SharedPatterns(answers, work.habits, work.counted)
		return `{"habits":` + strconv.Itoa(len(found)) + `}`, nil
	})
	return found, err
}

func (r *Runner) reviewDefine(ctx context.Context, x *run, work reviewWork) ([]habits.NewSuggestion, error) {
	if len(work.moved) == 0 {
		return nil, x.mark(ctx, stepDefine, "no corrections were moved")
	}
	var definitions []habits.NewSuggestion
	err := x.step(ctx, stepDefine, func(ctx context.Context) (string, error) {
		schema, err := corrections.DefineSchema(work.habits, len(work.moved))
		if err != nil {
			return "", err
		}
		input := corrections.DefineInput(work.habits, work.suggestions, work.moved)
		answer, err := x.askSchema(ctx, habitsDefinePrompt, ParamHabitsReviewModel, input, schema)
		if err != nil {
			return "", err
		}
		definitions, err = corrections.ParseDefinitions(answer, work.habits, work.suggestions, work.moved)
		if err != nil {
			return "", err
		}
		return `{"definitions":` + strconv.Itoa(len(definitions)) + `}`, nil
	})
	return definitions, err
}

func (r *Runner) reviewSave(ctx context.Context, x *run, until time.Time, suggestions []habits.NewSuggestion) error {
	return x.step(ctx, stepSave, func(ctx context.Context) (string, error) {
		review := habits.Review{Until: until, Suggestions: append([]habits.NewSuggestion{}, suggestions...)}
		if _, err := r.deps.Habits.AddHabitReview(ctx, review); err != nil {
			return "", domain.WrapError(err)
		}
		for _, suggestion := range suggestions {
			key := "habits_suggested"
			if suggestion.Kind == habits.SuggestionDefinition {
				key = "definitions_suggested"
			}
			x.count(key, 1)
			x.suggestions = append(x.suggestions, notify.Suggestion{Kind: string(suggestion.Kind), Name: suggestion.Name, Reason: suggestion.Reason})
		}
		return `{"suggestions":` + strconv.Itoa(len(suggestions)) + `}`, nil
	})
}
