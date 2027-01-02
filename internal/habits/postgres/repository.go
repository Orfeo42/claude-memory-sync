package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/habits"
)

const (
	invalidTextRepresentation = "22P02"
	firstIDSuffix             = 2
)

const habitColumns = `id, name, definition, instead, to_jsonb(signs) AS signs, to_jsonb(not_this) AS not_this, position, created_at, updated_at`

const listHabitsQuery = `SELECT ` + habitColumns + ` FROM habits ORDER BY position, id`

const updateHabitQuery = `
UPDATE habits SET
    name = :name,
    definition = :definition,
    instead = :instead,
    signs = ARRAY(SELECT jsonb_array_elements_text(CAST(:signs AS jsonb))),
    not_this = ARRAY(SELECT jsonb_array_elements_text(CAST(:not_this AS jsonb))),
    updated_at = now()
WHERE id = :id
RETURNING ` + habitColumns

const addCasesQuery = `
INSERT INTO habit_cases (
    machine, project, session, at, asked, did, said, user_message, afterward, habit_id, second_habit_id, verdict,
    sorted_habit_id, sorted_verdict
)
SELECT c.machine, c.project, c.session, c.at, c.asked, c.did, c.said, c."user", c.afterward,
    c.habit_id, c.second_habit_id, c.verdict, c.habit_id, c.verdict
FROM jsonb_to_recordset(CAST(:cases AS jsonb)) AS c(
    machine text, project text, session text, at timestamptz, asked text, did text, said text, "user" text,
    afterward text, habit_id text, second_habit_id text, verdict text
)
ON CONFLICT (machine, project, session, at) DO NOTHING`

const caseColumns = `CAST(id AS text) AS id, machine, project, session, at, asked, did, said, user_message, afterward,
    habit_id, second_habit_id, verdict, created_at, decided_at, sorted_habit_id, sorted_verdict`

const listCasesQuery = `
SELECT ` + caseColumns + `
FROM habit_cases
WHERE deleted_at IS NULL
    AND (CAST(:habit_id AS text) IS NULL OR habit_id = CAST(:habit_id AS text))
    AND (NOT CAST(:no_habit AS boolean) OR habit_id IS NULL)
    AND (CAST(:verdict AS text) = '' OR verdict = CAST(:verdict AS text))
    AND (CAST(:before AS timestamptz) IS NULL OR (at, id) < (CAST(:before AS timestamptz), CAST(:before_id AS uuid)))
    AND (
        (CAST(:changed_after AS timestamptz) IS NULL AND CAST(:changed_until AS timestamptz) IS NULL)
        OR (
            created_at > COALESCE(CAST(:changed_after AS timestamptz), '-infinity')
            AND created_at <= COALESCE(CAST(:changed_until AS timestamptz), 'infinity')
        )
        OR (
            decided_at > COALESCE(CAST(:changed_after AS timestamptz), '-infinity')
            AND decided_at <= COALESCE(CAST(:changed_until AS timestamptz), 'infinity')
        )
    )
ORDER BY at DESC, id DESC
LIMIT :limit`

const decideCaseQuery = `
UPDATE habit_cases SET
    verdict = :verdict,
    habit_id = :habit_id,
    second_habit_id = NULL,
    decided_at = now()
WHERE id = CAST(:id AS uuid) AND deleted_at IS NULL
RETURNING ` + caseColumns

const deleteCaseQuery = `
UPDATE habit_cases SET
    asked = '',
    did = '',
    said = '',
    user_message = '',
    afterward = '',
    habit_id = NULL,
    second_habit_id = NULL,
    sorted_habit_id = NULL,
    sorted_verdict = NULL,
    decided_at = NULL,
    deleted_at = now()
WHERE id = CAST(:id AS uuid) AND deleted_at IS NULL`

const caseTotalsQuery = `
SELECT
    (
        SELECT count(*)
        FROM habit_cases c
        WHERE c.deleted_at IS NULL AND c.verdict = 'counted' AND c.habit_id IS NULL
    ) AS without_habit,
    (
        SELECT COALESCE(
            jsonb_agg(jsonb_build_object('habit_id', h.id, 'cases', (
                SELECT count(*)
                FROM habit_cases c
                WHERE c.deleted_at IS NULL AND c.verdict = 'counted' AND c.habit_id = h.id
            )) ORDER BY h.position, h.id),
            CAST('[]' AS jsonb)
        )
        FROM habits h
    ) AS habits`

const storeSessionDaysQuery = `
INSERT INTO session_days (machine, project, session, day, messages, commands, commands_with_errors)
SELECT DISTINCT ON (1, 2, 3, 4)
    d ->> 'machine', d ->> 'project', d ->> 'session', CAST(d ->> 'day' AS date),
    CAST(d ->> 'messages' AS bigint), CAST(d ->> 'commands' AS bigint), CAST(d ->> 'commands_with_errors' AS bigint)
FROM jsonb_array_elements(CAST(:days AS jsonb)) WITH ORDINALITY AS t(d, n)
ORDER BY 1, 2, 3, 4, n DESC
ON CONFLICT (machine, project, session, day) DO UPDATE SET
    messages = EXCLUDED.messages,
    commands = EXCLUDED.commands,
    commands_with_errors = EXCLUDED.commands_with_errors`

const deleteSessionDataQuery = `
WITH scopes AS (
    SELECT COALESCE(machine, '') AS machine, COALESCE(project, '') AS project, COALESCE(session, '') AS session
    FROM jsonb_to_recordset(CAST(:scopes AS jsonb)) AS r(machine text, project text, session text)
), deleted_cases AS (
    DELETE FROM habit_cases c
    USING scopes s
    WHERE c.project = s.project
        AND (s.machine = '' OR (c.machine = s.machine AND c.session = s.session))
    RETURNING c.deleted_at
), deleted_days AS (
    DELETE FROM session_days d
    USING scopes s
    WHERE d.project = s.project
        AND (s.machine = '' OR (d.machine = s.machine AND d.session = s.session))
)
SELECT count(*) FROM deleted_cases WHERE deleted_at IS NULL`

const listWeeksQuery = `
WITH weeks AS (
    SELECT
        CAST(week AS date) AS first_day,
        week AT TIME ZONE 'UTC' AS from_at,
        (week + interval '1 week') AT TIME ZONE 'UTC' AS to_at
    FROM generate_series(
        date_trunc('week', now() AT TIME ZONE 'UTC') - make_interval(weeks => CAST(:weeks AS integer) - 1),
        date_trunc('week', now() AT TIME ZONE 'UTC'),
        interval '1 week'
    ) AS week
)
SELECT
    to_char(w.first_day, 'YYYY-MM-DD') AS start,
    days.messages,
    days.commands,
    days.commands_with_errors,
    cases.corrections,
    cases.without_habit,
    counts.habits
FROM weeks w
CROSS JOIN LATERAL (
    SELECT
        CAST(COALESCE(sum(d.messages), 0) AS bigint) AS messages,
        CAST(COALESCE(sum(d.commands), 0) AS bigint) AS commands,
        CAST(COALESCE(sum(d.commands_with_errors), 0) AS bigint) AS commands_with_errors
    FROM session_days d
    WHERE d.day >= w.first_day AND d.day < w.first_day + 7
) AS days
CROSS JOIN LATERAL (
    SELECT
        count(*) AS corrections,
        count(*) FILTER (WHERE c.habit_id IS NULL) AS without_habit
    FROM habit_cases c
    WHERE c.deleted_at IS NULL AND c.verdict = 'counted' AND c.at >= w.from_at AND c.at < w.to_at
) AS cases
CROSS JOIN LATERAL (
    SELECT COALESCE(
        jsonb_agg(jsonb_build_object('habit_id', h.id, 'cases', (
            SELECT count(*)
            FROM habit_cases c
            WHERE c.deleted_at IS NULL AND c.habit_id = h.id AND c.verdict = 'counted' AND c.at >= w.from_at AND c.at < w.to_at
        )) ORDER BY h.position, h.id) FILTER (WHERE h.created_at <= w.from_at),
        CAST('[]' AS jsonb)
    ) AS habits
    FROM habits h
) AS counts
ORDER BY w.first_day`

const suggestionColumns = `CAST(id AS text) AS id, kind, habit_id, name, definition, instead,
    to_jsonb(signs) AS signs, to_jsonb(not_this) AS not_this, reason, to_jsonb(case_ids) AS case_ids, runs_found,
    status, decided_reason, created_at, decided_at, based_on`

const reviewStateQuery = `SELECT max(until) AS last_until, now() AS now FROM habit_reviews`

const addReviewQuery = `
WITH review AS (
    INSERT INTO habit_reviews (until) VALUES (:until) RETURNING id, until
)
INSERT INTO habit_suggestions (
    review_id, kind, habit_id, name, definition, instead, signs, not_this, reason, case_ids, runs_found, based_on
)
SELECT review.id, s.kind, s.habit_id, s.name, s.definition, s.instead,
    ARRAY(SELECT jsonb_array_elements_text(s.signs)),
    ARRAY(SELECT jsonb_array_elements_text(s.not_this)),
    s.reason,
    ARRAY(SELECT CAST(jsonb_array_elements_text(s.case_ids) AS uuid)),
    s.runs_found, review.until
FROM review, jsonb_to_recordset(CAST(:suggestions AS jsonb)) AS s(
    kind text, habit_id text, name text, definition text, instead text, signs jsonb, not_this jsonb, reason text,
    case_ids jsonb, runs_found integer
)
RETURNING ` + suggestionColumns

const listSuggestionsQuery = `
SELECT ` + suggestionColumns + `
FROM habit_suggestions
WHERE CAST(:status AS text) = '' OR status = CAST(:status AS text)
ORDER BY created_at DESC, id DESC`

const getSuggestionQuery = `
SELECT ` + suggestionColumns + `
FROM habit_suggestions
WHERE id = CAST(:id AS uuid)`

const lockSuggestionQuery = getSuggestionQuery + `
FOR UPDATE`

const suggestionCasesQuery = `
SELECT ` + caseColumns + `
FROM habit_cases
WHERE deleted_at IS NULL
    AND id IN (SELECT unnest(s.case_ids) FROM habit_suggestions s WHERE s.id = CAST(:id AS uuid))
ORDER BY at DESC, id DESC`

const lockHabitsQuery = `LOCK TABLE habits IN SHARE ROW EXCLUSIVE MODE`

const insertHabitQuery = `
INSERT INTO habits (id, name, definition, instead, signs, not_this, position)
VALUES (
    :id, :name, :definition, :instead,
    ARRAY(SELECT jsonb_array_elements_text(CAST(:signs AS jsonb))),
    ARRAY(SELECT jsonb_array_elements_text(CAST(:not_this AS jsonb))),
    1
)`

const shiftHabitsQuery = `UPDATE habits SET position = position + 1 WHERE id <> :id`

const moveCasesQuery = `
UPDATE habit_cases SET
    second_habit_id = habit_id,
    habit_id = :habit_id
WHERE id IN (SELECT unnest(s.case_ids) FROM habit_suggestions s WHERE s.id = CAST(:suggestion_id AS uuid))
    AND decided_at IS NULL
    AND deleted_at IS NULL
    AND verdict <> 'not_correction'`

const decideSuggestionQuery = `
UPDATE habit_suggestions SET
    status = :status,
    decided_reason = :decided_reason,
    decided_at = now(),
    name = :name,
    definition = :definition,
    instead = :instead,
    signs = ARRAY(SELECT jsonb_array_elements_text(CAST(:signs AS jsonb))),
    not_this = ARRAY(SELECT jsonb_array_elements_text(CAST(:not_this AS jsonb)))
WHERE id = CAST(:id AS uuid)
RETURNING ` + suggestionColumns

type Repository struct {
	db *sqlx.DB
}

var _ habits.Repository = (*Repository)(nil)

func New(db *sqlx.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) ListHabits(ctx context.Context) ([]habits.Habit, error) {
	var rows []habitRow
	if err := r.db.SelectContext(ctx, &rows, listHabitsQuery); err != nil {
		return nil, domain.Error(err, "list habits")
	}
	list := make([]habits.Habit, 0, len(rows))
	for _, row := range rows {
		habit, err := row.toHabit()
		if err != nil {
			return nil, err
		}
		list = append(list, habit)
	}
	return list, nil
}

func (r *Repository) UpdateHabit(ctx context.Context, id string, text habits.HabitText) (habits.Habit, error) {
	bound, err := habitArgs(id, text)
	if err != nil {
		return habits.Habit{}, err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return habits.Habit{}, domain.Error(err, "begin update habit", slog.String("habit_id", id))
	}
	habit, err := updateHabit(ctx, tx, bound)
	if err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			return habits.Habit{}, errors.Join(err, domain.Error(rollbackErr, "rollback transaction"))
		}
		return habits.Habit{}, err
	}
	if err := tx.Commit(); err != nil {
		return habits.Habit{}, domain.Error(err, "commit update habit", slog.String("habit_id", id))
	}
	return habit, nil
}

func updateHabit(ctx context.Context, tx *sqlx.Tx, bound updateHabitArgs) (habits.Habit, error) {
	if _, err := lockHabitsForTitle(ctx, tx, bound); err != nil {
		return habits.Habit{}, err
	}
	query, args, err := tx.BindNamed(updateHabitQuery, bound)
	if err != nil {
		return habits.Habit{}, domain.Error(err, "bind update habit", slog.String("habit_id", bound.ID))
	}
	var rows []habitRow
	if err := tx.SelectContext(ctx, &rows, query, args...); err != nil {
		return habits.Habit{}, domain.Error(err, "update habit", slog.String("habit_id", bound.ID))
	}
	if len(rows) == 0 {
		return habits.Habit{}, domain.Error(domain.ErrNotFound, "habit not found", slog.String("habit_id", bound.ID))
	}
	return rows[0].toHabit()
}

func lockHabitsForTitle(ctx context.Context, tx *sqlx.Tx, habit updateHabitArgs) (map[string]bool, error) {
	if _, err := tx.ExecContext(ctx, lockHabitsQuery); err != nil {
		return nil, domain.Error(err, "lock habits")
	}
	var rows []habitRow
	if err := tx.SelectContext(ctx, &rows, listHabitsQuery); err != nil {
		return nil, domain.Error(err, "list habits for title check")
	}
	title := habits.Slug(habit.Name)
	ids := make(map[string]bool, len(rows))
	for _, row := range rows {
		if row.ID != habit.ID && habits.Slug(row.Name) == title {
			return nil, domain.Error(domain.ErrConflict, "another habit already has this title", slog.String("habit_id", row.ID))
		}
		ids[row.ID] = true
	}
	return ids, nil
}

func (r *Repository) AddCases(ctx context.Context, cases []habits.NewCase) (int, error) {
	encoded, err := json.Marshal(cases)
	if err != nil {
		return 0, domain.Error(err, "encode habit cases")
	}
	result, err := r.db.NamedExecContext(ctx, addCasesQuery, addCasesArgs{Cases: string(encoded)})
	if err != nil {
		return 0, domain.Error(err, "add habit cases")
	}
	created, err := result.RowsAffected()
	if err != nil {
		return 0, domain.Error(err, "count added habit cases")
	}
	return int(created), nil
}

func (r *Repository) ListCases(ctx context.Context, filter habits.CaseFilter) ([]habits.Case, error) {
	bound := listCasesArgs{
		HabitID: filter.HabitID,
		NoHabit: filter.NoHabit,
		Verdict: string(filter.Verdict),
		Limit:   filter.Limit,

		ChangedAfter: filter.ChangedAfter,
		ChangedUntil: filter.ChangedUntil,
	}
	if filter.Before != nil {
		bound.Before = &filter.Before.At
		bound.BeforeID = &filter.Before.ID
	}
	query, args, err := r.db.BindNamed(listCasesQuery, bound)
	if err != nil {
		return nil, domain.Error(err, "bind list habit cases")
	}
	var rows []caseRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, domain.Error(err, "list habit cases")
	}
	list := make([]habits.Case, 0, len(rows))
	for _, row := range rows {
		list = append(list, row.toCase())
	}
	return list, nil
}

func (r *Repository) CaseTotals(ctx context.Context) (habits.CaseTotals, error) {
	var row caseTotalsRow
	if err := r.db.GetContext(ctx, &row, caseTotalsQuery); err != nil {
		return habits.CaseTotals{}, domain.Error(err, "count habit cases")
	}
	totals := []habits.HabitTotal{}
	if err := json.Unmarshal(row.Habits, &totals); err != nil {
		return habits.CaseTotals{}, domain.Error(err, "decode habit case totals")
	}
	return habits.CaseTotals{Habits: totals, WithoutHabit: row.WithoutHabit}, nil
}

func (r *Repository) DecideCase(ctx context.Context, id string, decision habits.Decision) (habits.Case, error) {
	query, args, err := r.db.BindNamed(decideCaseQuery, decideArgs{
		ID:      id,
		HabitID: decision.HabitID,
		Verdict: string(decision.Verdict),
	})
	if err != nil {
		return habits.Case{}, domain.Error(err, "bind decide habit case", slog.String("case_id", id))
	}
	var rows []caseRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		if isInvalidText(err) {
			return habits.Case{}, domain.Error(domain.ErrNotFound, "habit case not found", slog.String("case_id", id))
		}
		return habits.Case{}, domain.Error(err, "decide habit case", slog.String("case_id", id))
	}
	if len(rows) == 0 {
		return habits.Case{}, domain.Error(domain.ErrNotFound, "habit case not found", slog.String("case_id", id))
	}
	return rows[0].toCase(), nil
}

func (r *Repository) DeleteCase(ctx context.Context, id string) error {
	result, err := r.db.NamedExecContext(ctx, deleteCaseQuery, deleteCaseArgs{ID: id})
	if err != nil {
		if isInvalidText(err) {
			return domain.Error(domain.ErrNotFound, "habit case not found", slog.String("case_id", id))
		}
		return domain.Error(err, "delete habit case", slog.String("case_id", id))
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return domain.Error(err, "count deleted habit cases", slog.String("case_id", id))
	}
	if deleted == 0 {
		return domain.Error(domain.ErrNotFound, "habit case not found", slog.String("case_id", id))
	}
	return nil
}

func (r *Repository) StoreSessionDays(ctx context.Context, days []habits.SessionDay) (int, error) {
	encoded, err := json.Marshal(days)
	if err != nil {
		return 0, domain.Error(err, "encode session days")
	}
	result, err := r.db.NamedExecContext(ctx, storeSessionDaysQuery, storeDaysArgs{Days: string(encoded)})
	if err != nil {
		return 0, domain.Error(err, "store session days")
	}
	stored, err := result.RowsAffected()
	if err != nil {
		return 0, domain.Error(err, "count stored session days")
	}
	return int(stored), nil
}

func (r *Repository) DeleteSessionData(ctx context.Context, scopes []habits.SessionScope) (int, error) {
	encoded, err := json.Marshal(scopes)
	if err != nil {
		return 0, domain.Error(err, "encode session scopes")
	}
	query, args, err := r.db.BindNamed(deleteSessionDataQuery, deleteSessionDataArgs{Scopes: string(encoded)})
	if err != nil {
		return 0, domain.Error(err, "bind delete session data")
	}
	var deleted int
	if err := r.db.GetContext(ctx, &deleted, query, args...); err != nil {
		return 0, domain.Error(err, "delete session data")
	}
	return deleted, nil
}

func (r *Repository) ListWeeks(ctx context.Context, weeks int) ([]habits.Week, error) {
	query, args, err := r.db.BindNamed(listWeeksQuery, listWeeksArgs{Weeks: weeks})
	if err != nil {
		return nil, domain.Error(err, "bind list weeks", slog.Int("weeks", weeks))
	}
	var rows []weekRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, domain.Error(err, "list weeks", slog.Int("weeks", weeks))
	}
	list := make([]habits.Week, 0, len(rows))
	for _, row := range rows {
		week, err := row.toWeek()
		if err != nil {
			return nil, err
		}
		list = append(list, week)
	}
	return list, nil
}

func (r *Repository) ReviewState(ctx context.Context) (habits.ReviewState, error) {
	var row reviewStateRow
	if err := r.db.GetContext(ctx, &row, reviewStateQuery); err != nil {
		return habits.ReviewState{}, domain.Error(err, "get habit review state")
	}
	return habits.ReviewState{LastUntil: row.LastUntil, Now: row.Now}, nil
}

func (r *Repository) AddReview(ctx context.Context, review habits.Review) ([]habits.Suggestion, error) {
	encoded, err := json.Marshal(review.Suggestions)
	if err != nil {
		return nil, domain.Error(err, "encode habit suggestions")
	}
	query, args, err := r.db.BindNamed(addReviewQuery, addReviewArgs{Until: review.Until, Suggestions: string(encoded)})
	if err != nil {
		return nil, domain.Error(err, "bind add habit review")
	}
	var rows []suggestionRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		if isInvalidText(err) {
			return nil, domain.Error(domain.ErrValidation, "malformed case id")
		}
		return nil, domain.Error(err, "add habit review")
	}
	list := make([]habits.Suggestion, 0, len(rows))
	for _, row := range rows {
		suggestion, err := row.toSuggestion()
		if err != nil {
			return nil, err
		}
		list = append(list, suggestion)
	}
	return list, nil
}

func (r *Repository) ListSuggestions(ctx context.Context, status habits.SuggestionStatus) ([]habits.Suggestion, error) {
	query, args, err := r.db.BindNamed(listSuggestionsQuery, listSuggestionsArgs{Status: string(status)})
	if err != nil {
		return nil, domain.Error(err, "bind list habit suggestions")
	}
	var rows []suggestionRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, domain.Error(err, "list habit suggestions")
	}
	list := make([]habits.Suggestion, 0, len(rows))
	for _, row := range rows {
		suggestion, err := row.toSuggestion()
		if err != nil {
			return nil, err
		}
		list = append(list, suggestion)
	}
	return list, nil
}

func (r *Repository) GetSuggestion(ctx context.Context, id string) (habits.Suggestion, error) {
	return readSuggestion(ctx, r.db, getSuggestionQuery, id)
}

func readSuggestion(ctx context.Context, db sqlx.ExtContext, named, id string) (habits.Suggestion, error) {
	query, args, err := db.BindNamed(named, suggestionIDArgs{ID: id})
	if err != nil {
		return habits.Suggestion{}, domain.Error(err, "bind read habit suggestion", slog.String("suggestion_id", id))
	}
	var row suggestionRow
	if err := sqlx.GetContext(ctx, db, &row, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) || isInvalidText(err) {
			return habits.Suggestion{}, domain.Error(domain.ErrNotFound, "habit suggestion not found", slog.String("suggestion_id", id))
		}
		return habits.Suggestion{}, domain.Error(err, "read habit suggestion", slog.String("suggestion_id", id))
	}
	return row.toSuggestion()
}

func (r *Repository) SuggestionCases(ctx context.Context, id string) ([]habits.Case, error) {
	if _, err := r.GetSuggestion(ctx, id); err != nil {
		return nil, err
	}
	query, args, err := r.db.BindNamed(suggestionCasesQuery, suggestionIDArgs{ID: id})
	if err != nil {
		return nil, domain.Error(err, "bind list suggestion cases", slog.String("suggestion_id", id))
	}
	var rows []caseRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, domain.Error(err, "list suggestion cases", slog.String("suggestion_id", id))
	}
	list := make([]habits.Case, 0, len(rows))
	for _, row := range rows {
		list = append(list, row.toCase())
	}
	return list, nil
}

func (r *Repository) DecideSuggestion(ctx context.Context, id string, decision habits.SuggestionDecision) (habits.Suggestion, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return habits.Suggestion{}, domain.Error(err, "begin decide habit suggestion", slog.String("suggestion_id", id))
	}
	decided, err := decideSuggestion(ctx, tx, id, decision)
	if err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			return habits.Suggestion{}, errors.Join(err, domain.Error(rollbackErr, "rollback transaction"))
		}
		return habits.Suggestion{}, err
	}
	if err := tx.Commit(); err != nil {
		return habits.Suggestion{}, domain.Error(err, "commit decide habit suggestion", slog.String("suggestion_id", id))
	}
	return decided, nil
}

func decideSuggestion(ctx context.Context, tx *sqlx.Tx, id string, decision habits.SuggestionDecision) (habits.Suggestion, error) {
	suggestion, err := readSuggestion(ctx, tx, lockSuggestionQuery, id)
	if err != nil {
		return habits.Suggestion{}, err
	}
	if suggestion.Status != habits.SuggestionPending {
		return habits.Suggestion{}, domain.Error(domain.ErrConflict, "habit suggestion is already decided", slog.String("suggestion_id", id))
	}

	text := suggestion.HabitText
	if decision.Text != nil {
		text = *decision.Text
	}
	encoded, err := habitArgs(id, text)
	if err != nil {
		return habits.Suggestion{}, err
	}

	status := habits.SuggestionRejected
	if decision.Approve {
		status = habits.SuggestionApproved
		if err := applySuggestion(ctx, tx, suggestion, encoded); err != nil {
			return habits.Suggestion{}, err
		}
	}

	query, args, err := tx.BindNamed(decideSuggestionQuery, decideSuggestionArgs{
		updateHabitArgs: encoded,
		Status:          string(status),
		DecidedReason:   decision.Reason,
	})
	if err != nil {
		return habits.Suggestion{}, domain.Error(err, "bind decide habit suggestion", slog.String("suggestion_id", id))
	}
	var decided suggestionRow
	if err := tx.GetContext(ctx, &decided, query, args...); err != nil {
		return habits.Suggestion{}, domain.Error(err, "decide habit suggestion", slog.String("suggestion_id", id))
	}
	return decided.toSuggestion()
}

func applySuggestion(ctx context.Context, tx *sqlx.Tx, suggestion habits.Suggestion, habit updateHabitArgs) error {
	if suggestion.Kind == habits.SuggestionDefinition {
		habit.ID = *suggestion.HabitID
		if _, err := lockHabitsForTitle(ctx, tx, habit); err != nil {
			return err
		}
		if _, err := tx.NamedExecContext(ctx, updateHabitQuery, habit); err != nil {
			return domain.Error(err, "update suggested habit", slog.String("habit_id", habit.ID))
		}
		return nil
	}

	slug := habits.Slug(habit.Name)
	if slug == "" {
		return domain.Error(domain.ErrValidation, "habit name holds no letters or digits", slog.String("suggestion_id", suggestion.ID))
	}
	habit.ID = ""
	taken, err := lockHabitsForTitle(ctx, tx, habit)
	if err != nil {
		return err
	}
	habit.ID = slug
	for suffix := firstIDSuffix; taken[habit.ID]; suffix++ {
		habit.ID = slug + "-" + strconv.Itoa(suffix)
	}
	if _, err := tx.NamedExecContext(ctx, insertHabitQuery, habit); err != nil {
		return domain.Error(err, "insert suggested habit", slog.String("habit_id", habit.ID))
	}
	if _, err := tx.NamedExecContext(ctx, shiftHabitsQuery, habit); err != nil {
		return domain.Error(err, "shift habits", slog.String("habit_id", habit.ID))
	}
	if _, err := tx.NamedExecContext(ctx, moveCasesQuery, moveCasesArgs{HabitID: habit.ID, SuggestionID: suggestion.ID}); err != nil {
		return domain.Error(err, "move cases to suggested habit", slog.String("habit_id", habit.ID))
	}
	return nil
}

func isInvalidText(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == invalidTextRepresentation
}
