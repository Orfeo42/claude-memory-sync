package flows

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strconv"

	"claude-memory-sync/internal/corrections"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/habits"
)

const (
	habitsMarkPrompt = "habits-mark"
	habitsSortPrompt = "habits-sort"

	habitsCasesPerCall  = 500
	habitsDaysPerCall   = 1000
	habitsScopesPerCall = 1000
)

type habitsWork struct {
	batches    []corrections.Batch
	habits     []habits.Habit
	limit      int
	messages   int
	unreadable int
}

type habitsPick struct {
	Batches    int `json:"batches"`
	Limit      int `json:"limit"`
	Unreadable int `json:"unreadable"`
	Messages   int `json:"messages"`
}

type habitsReport struct {
	Messages      int `json:"messages"`
	Corrections   int `json:"corrections"`
	WithoutHabit  int `json:"without_habit"`
	NotCorrection int `json:"not_correction"`
}

func (r *Runner) habits(ctx context.Context, x *run) error {
	var work habitsWork
	err := x.step(ctx, stepPickSessions, func(ctx context.Context) (string, error) {
		marked, err := r.deps.Sessions.DeletedKeys(ctx)
		if err != nil {
			return "", domain.WrapError(err)
		}
		if err := r.deleteHabitData(ctx, marked); err != nil {
			return "", err
		}
		work, err = r.habitsPlan(ctx)
		if err != nil {
			return "", err
		}
		x.count("sessions_unreadable", work.unreadable)

		out, err := json.Marshal(habitsPick{Batches: len(work.batches), Limit: work.limit, Unreadable: work.unreadable, Messages: work.messages})
		if err != nil {
			return "", domain.Error(err, "encode habits plan failed")
		}
		return string(out), nil
	})
	if err != nil {
		return err
	}

	return r.habitsBatches(ctx, x, work)
}

func (r *Runner) habitsPlan(ctx context.Context) (habitsWork, error) {
	list, err := r.deps.Habits.ListHabits(ctx)
	if err != nil {
		return habitsWork{}, domain.WrapError(err)
	}
	if len(list) == 0 {
		return habitsWork{}, domain.Error(domain.ErrValidation, "no habits are set up to sort corrections into")
	}
	read, err := r.deps.HabitsProgress.Load()
	if err != nil {
		return habitsWork{}, err
	}
	raw, err := r.deps.Settings.Param(ctx, ParamHabitsMaxCalls)
	if err != nil {
		return habitsWork{}, domain.WrapError(err, slog.String("param", ParamHabitsMaxCalls))
	}
	limit, err := strconv.Atoi(raw)
	if err != nil {
		return habitsWork{}, domain.Error(domain.ErrValidation, "habits_max_calls is not an integer", slog.String("value", raw))
	}
	planned, err := corrections.Plan(ctx, r.deps.Sessions, read)
	if err != nil {
		return habitsWork{}, err
	}
	return habitsWork{
		batches:    corrections.Batches(planned),
		habits:     list,
		limit:      limit,
		messages:   len(planned.Moments),
		unreadable: planned.Unreadable,
	}, nil
}

func (r *Runner) habitsBatches(ctx context.Context, x *run, work habitsWork) error {
	x.count("messages_read", 0)
	x.count("corrections_found", 0)
	x.count("corrections_without_habit", 0)

	failed := map[extractstore.Key]bool{}
	ran := 0
	for i, batch := range work.batches {
		name := stepHabitsPrefix + strconv.Itoa(i+1)
		if slices.ContainsFunc(batch.Moments, func(m habits.Moment) bool { return failed[momentSession(m)] }) {
			markFailed(failed, batch.Moments)
			if err := x.mark(ctx, name, "an earlier part of a session failed; these messages are read again next run"); err != nil {
				return err
			}
			continue
		}
		if len(batch.Moments) > 0 && ran >= work.limit {
			break
		}
		ran++
		err := x.step(ctx, name, func(ctx context.Context) (string, error) {
			return r.habitsBatch(ctx, x, work.habits, batch)
		})
		if err == nil {
			continue
		}
		if ctx.Err() != nil {
			return domain.Error(ctx.Err(), "habits cancelled")
		}
		markFailed(failed, batch.Moments)
	}
	x.count("batches_waiting", len(work.batches)-ran)
	return nil
}

func markFailed(failed map[extractstore.Key]bool, moments []habits.Moment) {
	for _, moment := range moments {
		failed[momentSession(moment)] = true
	}
}

func momentSession(moment habits.Moment) extractstore.Key {
	return extractstore.Key{Machine: moment.Machine, Project: moment.Project, Session: moment.Session}
}

func (r *Runner) habitsBatch(ctx context.Context, x *run, list []habits.Habit, batch corrections.Batch) (string, error) {
	marked, err := r.habitsMark(ctx, x, batch.Moments)
	if err != nil {
		return "", err
	}
	cases, err := r.habitsSort(ctx, x, list, marked)
	if err != nil {
		return "", err
	}
	if err := r.habitsStore(ctx, cases, batch); err != nil {
		return "", err
	}

	report := habitsReport{Messages: len(batch.Moments)}
	for _, sorted := range cases {
		if sorted.Verdict == habits.VerdictNotCorrection {
			report.NotCorrection++
			continue
		}
		report.Corrections++
		if sorted.HabitID == nil {
			report.WithoutHabit++
		}
	}
	x.count("messages_read", report.Messages)
	x.count("corrections_found", report.Corrections)
	x.count("corrections_without_habit", report.WithoutHabit)

	out, err := json.Marshal(report)
	if err != nil {
		return "", domain.Error(err, "encode habits result failed")
	}
	return string(out), nil
}

func (r *Runner) habitsStore(ctx context.Context, cases []habits.NewCase, batch corrections.Batch) error {
	for chunk := range slices.Chunk(cases, habitsCasesPerCall) {
		if _, err := r.deps.Habits.AddCases(ctx, chunk); err != nil {
			return domain.WrapError(err)
		}
	}
	for chunk := range slices.Chunk(batch.Days, habitsDaysPerCall) {
		if _, err := r.deps.Habits.StoreSessionDays(ctx, chunk); err != nil {
			return domain.WrapError(err)
		}
	}
	if err := r.habitsForgetDeleted(ctx, cases, batch.Days); err != nil {
		return err
	}
	return r.deps.HabitsProgress.Advance(batch.Read)
}

func (r *Runner) habitsForgetDeleted(ctx context.Context, cases []habits.NewCase, days []habits.SessionDay) error {
	sessions := map[extractstore.Key]bool{}
	for _, day := range days {
		sessions[extractstore.Key{Machine: day.Machine, Project: day.Project, Session: day.Session}] = true
	}
	for _, sorted := range cases {
		sessions[momentSession(sorted.Moment)] = true
	}
	var gone []extractstore.Key
	for key := range sessions {
		deleted, err := r.deps.Sessions.Deleted(key)
		if err != nil {
			return domain.WrapError(err)
		}
		if deleted {
			gone = append(gone, key)
		}
	}
	return r.deleteHabitData(ctx, gone)
}

func (r *Runner) deleteHabitData(ctx context.Context, keys []extractstore.Key) error {
	scopes := make([]habits.SessionScope, 0, len(keys))
	for _, key := range keys {
		scopes = append(scopes, habits.SessionScope{Machine: key.Machine, Project: key.Project, Session: key.Session})
	}
	for chunk := range slices.Chunk(scopes, habitsScopesPerCall) {
		if _, err := r.deps.Habits.DeleteSessionData(ctx, chunk); err != nil {
			return domain.WrapError(err)
		}
	}
	return nil
}

func (r *Runner) habitsMark(ctx context.Context, x *run, moments []habits.Moment) ([]habits.Moment, error) {
	if len(moments) == 0 {
		return nil, nil
	}
	schema, err := corrections.MarkSchema(len(moments))
	if err != nil {
		return nil, err
	}
	answer, err := x.askSchema(ctx, habitsMarkPrompt, ParamHabitsMarkModel, corrections.MarkInput(moments), schema)
	if err != nil {
		return nil, err
	}
	numbers, err := corrections.ParseMarks(answer, len(moments))
	if err != nil {
		return nil, err
	}
	marked := make([]habits.Moment, 0, len(numbers))
	for _, number := range numbers {
		marked = append(marked, moments[number])
	}
	return marked, nil
}

func (r *Runner) habitsSort(ctx context.Context, x *run, list []habits.Habit, marked []habits.Moment) ([]habits.NewCase, error) {
	var cases []habits.NewCase
	for _, group := range corrections.SortGroups(marked) {
		schema, err := corrections.SortSchema(list, len(group))
		if err != nil {
			return nil, err
		}
		answer, err := x.askSchema(ctx, habitsSortPrompt, ParamHabitsSortModel, corrections.SortInput(list, group), schema)
		if err != nil {
			return nil, err
		}
		sorted, err := corrections.ParseSorted(answer, list, len(group))
		if err != nil {
			return nil, err
		}
		for i, placed := range sorted {
			cases = append(cases, habits.NewCase{Moment: group[i], HabitID: placed.HabitID, SecondHabitID: placed.SecondHabitID, Verdict: placed.Verdict})
		}
	}
	return cases, nil
}
