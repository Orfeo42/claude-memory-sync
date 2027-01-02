package habits

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"claude-memory-sync/internal/domain"
)

const (
	defaultCaseLimit = 100
	defaultWeeks     = 12

	maxSourceRunes     = 500
	maxNameRunes       = 100
	maxDefinitionRunes = 4000
	maxInsteadRunes    = 2000
	maxEntries         = 20
	maxEntryRunes      = 1000
	maxReasonRunes     = 2000
	minRateBase        = 50
)

const (
	MaxSuggestionCases = 500
	NoHabitID          = "none"

	notCorrectionsID = "not-corrections"
	endPunctuation   = " .,;:!?…"
)

var slugSeparators = regexp.MustCompile(`[^a-z0-9]+`)

type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo, now: time.Now}
}

func (s *Service) ListHabits(ctx context.Context) ([]Habit, error) {
	list, err := s.repo.ListHabits(ctx)
	if err != nil {
		return nil, domain.WrapError(err)
	}
	if list == nil {
		return []Habit{}, nil
	}
	return list, nil
}

func (s *Service) UpdateHabit(ctx context.Context, id string, text HabitText) (Habit, error) {
	if err := ValidateText(text); err != nil {
		return Habit{}, domain.WrapError(err, slog.String("habit_id", id))
	}
	if text.Signs == nil {
		text.Signs = []string{}
	}
	if text.NotThis == nil {
		text.NotThis = []string{}
	}
	habit, err := s.repo.UpdateHabit(ctx, id, text)
	if err != nil {
		return Habit{}, domain.WrapError(err, slog.String("habit_id", id))
	}
	slog.InfoContext(ctx, "habit updated", slog.String("habit_id", habit.ID))
	return habit, nil
}

func (s *Service) AddCases(ctx context.Context, cases []NewCase) (int, error) {
	if len(cases) == 0 {
		return 0, nil
	}
	known, err := s.knownHabits(ctx)
	if err != nil {
		return 0, err
	}
	kept := make([]NewCase, 0, len(cases))
	for i, c := range cases {
		c.Asked = strings.ReplaceAll(c.Asked, "\x00", "")
		c.Did = strings.ReplaceAll(c.Did, "\x00", "")
		c.Said = strings.ReplaceAll(c.Said, "\x00", "")
		c.User = strings.ReplaceAll(c.User, "\x00", "")
		c.Afterward = strings.ReplaceAll(c.Afterward, "\x00", "")
		if c.User == "" {
			continue
		}
		kept = append(kept, c)
		if err := validateCase(c, known); err != nil {
			return 0, domain.WrapError(err, slog.Int("case_index", i))
		}
	}

	created, err := s.repo.AddCases(ctx, kept)
	if err != nil {
		return 0, domain.WrapError(err, slog.Int("cases", len(kept)))
	}
	slog.InfoContext(ctx, "habit cases added", slog.Int("received", len(cases)), slog.Int("created", created))
	return created, nil
}

func (s *Service) ListCases(ctx context.Context, filter CaseFilter) ([]Case, error) {
	if filter.Limit == 0 {
		filter.Limit = defaultCaseLimit
	}
	list, err := s.repo.ListCases(ctx, filter)
	if err != nil {
		return nil, domain.WrapError(err)
	}
	if list == nil {
		return []Case{}, nil
	}
	return list, nil
}

func (s *Service) CaseTotals(ctx context.Context) (CaseTotals, error) {
	totals, err := s.repo.CaseTotals(ctx)
	if err != nil {
		return CaseTotals{}, domain.WrapError(err)
	}
	if totals.Habits == nil {
		totals.Habits = []HabitTotal{}
	}
	return totals, nil
}

func (s *Service) DecideCase(ctx context.Context, id string, decision Decision) (Case, error) {
	switch decision.Verdict {
	case VerdictNotCorrection:
		decision.HabitID = nil
	case VerdictCounted:
		if decision.HabitID == nil {
			break
		}
		known, err := s.knownHabits(ctx)
		if err != nil {
			return Case{}, err
		}
		if !known[*decision.HabitID] {
			return Case{}, domain.Error(domain.ErrValidation, "unknown habit", slog.String("case_id", id))
		}
	default:
		return Case{}, domain.Error(domain.ErrValidation, "unknown verdict", slog.String("case_id", id))
	}

	decided, err := s.repo.DecideCase(ctx, id, decision)
	if err != nil {
		return Case{}, domain.WrapError(err, slog.String("case_id", id))
	}
	slog.InfoContext(ctx, "habit case decided",
		slog.String("case_id", decided.ID),
		slog.String("verdict", string(decided.Verdict)),
	)
	return decided, nil
}

func (s *Service) DeleteCase(ctx context.Context, id string) error {
	if err := s.repo.DeleteCase(ctx, id); err != nil {
		return domain.WrapError(err, slog.String("case_id", id))
	}
	slog.InfoContext(ctx, "habit case deleted", slog.String("case_id", id))
	return nil
}

func (s *Service) StoreSessionDays(ctx context.Context, days []SessionDay) (int, error) {
	if len(days) == 0 {
		return 0, nil
	}
	for i, d := range days {
		if d.Messages < 0 || d.Commands < 0 || d.CommandsWithErrors < 0 {
			return 0, domain.Error(domain.ErrValidation, "session day numbers must not be negative", slog.Int("day_index", i))
		}
		if d.CommandsWithErrors > d.Commands {
			return 0, domain.Error(domain.ErrValidation, "commands with errors exceed commands", slog.Int("day_index", i))
		}
		if _, err := time.Parse(time.DateOnly, d.Day); err != nil {
			return 0, domain.Error(domain.ErrValidation, "day must be YYYY-MM-DD", slog.Int("day_index", i))
		}
		if err := validateSource(d.Machine, d.Project, d.Session); err != nil {
			return 0, domain.WrapError(err, slog.Int("day_index", i))
		}
	}

	stored, err := s.repo.StoreSessionDays(ctx, days)
	if err != nil {
		return 0, domain.WrapError(err, slog.Int("days", len(days)))
	}
	slog.InfoContext(ctx, "session days stored", slog.Int("stored", stored))
	return stored, nil
}

func (s *Service) DeleteSessionData(ctx context.Context, scopes []SessionScope) (int, error) {
	if len(scopes) == 0 {
		return 0, nil
	}
	for i, scope := range scopes {
		if strings.TrimSpace(scope.Project) == "" {
			return 0, domain.Error(domain.ErrValidation, "project is required", slog.Int("scope_index", i))
		}
		if (scope.Machine == "") != (scope.Session == "") {
			return 0, domain.Error(domain.ErrValidation, "machine and session must be set together", slog.Int("scope_index", i))
		}
		if err := validateSource(scope.Machine, scope.Project, scope.Session); err != nil {
			return 0, domain.WrapError(err, slog.Int("scope_index", i))
		}
	}
	deleted, err := s.repo.DeleteSessionData(ctx, scopes)
	if err != nil {
		return 0, domain.WrapError(err, slog.Int("scopes", len(scopes)))
	}
	slog.InfoContext(ctx, "session data deleted", slog.Int("scopes", len(scopes)), slog.Int("deleted_cases", deleted))
	return deleted, nil
}

func (s *Service) ListWeeks(ctx context.Context, weeks int) ([]Week, error) {
	if weeks == 0 {
		weeks = defaultWeeks
	}
	list, err := s.repo.ListWeeks(ctx, weeks)
	if err != nil {
		return nil, domain.WrapError(err, slog.Int("weeks", weeks))
	}
	if list == nil {
		return []Week{}, nil
	}

	now := s.now()
	for i, week := range list {
		start, err := time.Parse(time.DateOnly, week.Start)
		if err != nil {
			return nil, domain.Error(err, "parse week start", slog.String("start", week.Start))
		}
		list[i].Complete = !now.Before(start.AddDate(0, 0, 7))
		list[i].CommandsWithErrorsPerHundred = perHundred(week.CommandsWithErrors, week.Commands)
		list[i].WithoutHabitPerHundred = perHundred(week.WithoutHabit, week.Messages)
		for j, habit := range week.Habits {
			list[i].Habits[j].PerHundredMessage = perHundred(habit.Cases, week.Messages)
		}
	}
	return list, nil
}

func (s *Service) ReviewState(ctx context.Context) (ReviewState, error) {
	state, err := s.repo.ReviewState(ctx)
	if err != nil {
		return ReviewState{}, domain.WrapError(err)
	}
	return state, nil
}

func (s *Service) AddReview(ctx context.Context, review Review) ([]Suggestion, error) {
	if review.Until.IsZero() {
		return nil, domain.Error(domain.ErrValidation, "review time is not set")
	}
	known, err := s.knownHabits(ctx)
	if err != nil {
		return nil, err
	}
	suggestions := make([]NewSuggestion, 0, len(review.Suggestions))
	for i, suggestion := range review.Suggestions {
		if err := validateSuggestion(suggestion, known); err != nil {
			return nil, domain.WrapError(err, slog.Int("suggestion_index", i))
		}
		if suggestion.Signs == nil {
			suggestion.Signs = []string{}
		}
		if suggestion.NotThis == nil {
			suggestion.NotThis = []string{}
		}
		if suggestion.CaseIDs == nil {
			suggestion.CaseIDs = []string{}
		}
		suggestions = append(suggestions, suggestion)
	}
	review.Suggestions = suggestions

	stored, err := s.repo.AddReview(ctx, review)
	if err != nil {
		return nil, domain.WrapError(err, slog.Int("suggestions", len(suggestions)))
	}
	slog.InfoContext(ctx, "habit review added", slog.Int("suggestions", len(stored)))
	if stored == nil {
		return []Suggestion{}, nil
	}
	return stored, nil
}

func (s *Service) ListSuggestions(ctx context.Context, status SuggestionStatus) ([]Suggestion, error) {
	list, err := s.repo.ListSuggestions(ctx, status)
	if err != nil {
		return nil, domain.WrapError(err)
	}
	if list == nil {
		return []Suggestion{}, nil
	}
	return list, nil
}

func (s *Service) GetSuggestion(ctx context.Context, id string) (Suggestion, error) {
	suggestion, err := s.repo.GetSuggestion(ctx, id)
	if err != nil {
		return Suggestion{}, domain.WrapError(err, slog.String("suggestion_id", id))
	}
	return suggestion, nil
}

func (s *Service) SuggestionCases(ctx context.Context, id string) ([]Case, error) {
	list, err := s.repo.SuggestionCases(ctx, id)
	if err != nil {
		return nil, domain.WrapError(err, slog.String("suggestion_id", id))
	}
	if list == nil {
		return []Case{}, nil
	}
	return list, nil
}

func (s *Service) DecideSuggestion(ctx context.Context, id string, decision SuggestionDecision) (Suggestion, error) {
	if err := ValidateReason(decision.Reason); err != nil {
		return Suggestion{}, domain.WrapError(err, slog.String("suggestion_id", id))
	}
	if decision.Text != nil && !decision.Approve {
		return Suggestion{}, domain.Error(domain.ErrValidation, "an edited text needs an approval", slog.String("suggestion_id", id))
	}
	if decision.Text != nil {
		text := *decision.Text
		if err := ValidateText(text); err != nil {
			return Suggestion{}, domain.WrapError(err, slog.String("suggestion_id", id))
		}
		if text.Signs == nil {
			text.Signs = []string{}
		}
		if text.NotThis == nil {
			text.NotThis = []string{}
		}
		decision.Text = &text
	}

	decided, err := s.repo.DecideSuggestion(ctx, id, decision)
	if err != nil {
		return Suggestion{}, domain.WrapError(err, slog.String("suggestion_id", id))
	}
	slog.InfoContext(ctx, "habit suggestion decided",
		slog.String("suggestion_id", decided.ID),
		slog.String("status", string(decided.Status)),
	)
	return decided, nil
}

func Slug(name string) string {
	return strings.Trim(slugSeparators.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

func TitleKey(name string) string {
	key := strings.Join(strings.Fields(strings.ToLower(name)), " ")
	return strings.TrimRight(key, endPunctuation)
}

func ReservedID(id string) bool {
	return id == NoHabitID || id == notCorrectionsID
}

func perHundred(count, total int) *float64 {
	if total < minRateBase {
		return nil
	}
	rate := math.Round(float64(count)*1000/float64(total)) / 10
	return &rate
}

func (s *Service) knownHabits(ctx context.Context) (map[string]bool, error) {
	list, err := s.repo.ListHabits(ctx)
	if err != nil {
		return nil, domain.WrapError(err)
	}
	known := make(map[string]bool, len(list))
	for _, habit := range list {
		known[habit.ID] = true
	}
	return known, nil
}

func validateCase(c NewCase, known map[string]bool) error {
	switch c.Verdict {
	case VerdictCounted:
	case VerdictNotCorrection:
		if c.HabitID != nil || c.SecondHabitID != nil {
			return domain.Error(domain.ErrValidation, "a case that is not a correction has no habit")
		}
	default:
		return domain.Error(domain.ErrValidation, "unknown verdict")
	}
	if c.HabitID != nil && !known[*c.HabitID] {
		return domain.Error(domain.ErrValidation, "unknown habit")
	}
	if c.SecondHabitID != nil && !known[*c.SecondHabitID] {
		return domain.Error(domain.ErrValidation, "unknown second habit")
	}
	return validateMoment(c.Moment)
}

func validateSuggestion(suggestion NewSuggestion, known map[string]bool) error {
	minCases := 0
	switch suggestion.Kind {
	case SuggestionNew:
		minCases = 1
		if suggestion.HabitID != nil {
			return domain.Error(domain.ErrValidation, "a new habit suggestion has no habit")
		}
	case SuggestionDefinition:
		if suggestion.HabitID == nil || !known[*suggestion.HabitID] {
			return domain.Error(domain.ErrValidation, "unknown habit")
		}
	default:
		return domain.Error(domain.ErrValidation, "unknown suggestion kind")
	}
	if len(suggestion.CaseIDs) < minCases || len(suggestion.CaseIDs) > MaxSuggestionCases {
		return domain.Error(domain.ErrValidation, "wrong number of cases")
	}
	if suggestion.RunsFound <= 0 {
		return domain.Error(domain.ErrValidation, "runs found must be positive")
	}
	return errors.Join(ValidateReason(suggestion.Reason), ValidateText(suggestion.HabitText))
}

func ValidateReason(reason string) error {
	if strings.Contains(reason, "\x00") || utf8.RuneCountInString(reason) > maxReasonRunes {
		return domain.Error(domain.ErrValidation, "reason is too long or holds a NUL character")
	}
	return nil
}

func validateMoment(m Moment) error {
	if m.At.IsZero() {
		return domain.Error(domain.ErrValidation, "case time is not set")
	}
	return validateSource(m.Machine, m.Project, m.Session)
}

func validateSource(machine, project, session string) error {
	for _, value := range []string{machine, project, session} {
		if strings.Contains(value, "\x00") {
			return domain.Error(domain.ErrValidation, "machine, project or session holds a NUL character")
		}
		if utf8.RuneCountInString(value) > maxSourceRunes {
			return domain.Error(domain.ErrValidation, "machine, project or session is too long", slog.Int("max_length", maxSourceRunes))
		}
	}
	return nil
}

func ValidateText(text HabitText) error {
	required := slices.Concat([]string{text.Name, text.Definition}, text.Signs, text.NotThis)
	if slices.ContainsFunc(required, func(value string) bool { return strings.TrimSpace(value) == "" }) {
		return domain.Error(domain.ErrValidation, "habit text is empty")
	}
	if strings.Contains(strings.Join(append(required, text.Instead), ""), "\x00") {
		return domain.Error(domain.ErrValidation, "habit text holds a NUL character")
	}
	if utf8.RuneCountInString(text.Name) > maxNameRunes || utf8.RuneCountInString(text.Definition) > maxDefinitionRunes ||
		utf8.RuneCountInString(text.Instead) > maxInsteadRunes ||
		len(text.Signs) > maxEntries || len(text.NotThis) > maxEntries {
		return domain.Error(domain.ErrValidation, "habit text is too long")
	}
	for _, entry := range slices.Concat(text.Signs, text.NotThis) {
		if utf8.RuneCountInString(entry) > maxEntryRunes {
			return domain.Error(domain.ErrValidation, "habit entry is too long", slog.Int("max_length", maxEntryRunes))
		}
	}
	return nil
}
