package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/habits"
)

const invalidTextRepresentation = "22P02"

const habitColumns = `id, name, definition, instead, to_jsonb(signs) AS signs, to_jsonb(not_this) AS not_this, position, updated_at`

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
    machine, project, session, at, asked, did, said, user_message, afterward, habit_id, second_habit_id, verdict
)
SELECT c.machine, c.project, c.session, c.at, c.asked, c.did, c.said, c."user", c.afterward,
    c.habit_id, c.second_habit_id, c.verdict
FROM jsonb_to_recordset(CAST(:cases AS jsonb)) AS c(
    machine text, project text, session text, at timestamptz, asked text, did text, said text, "user" text,
    afterward text, habit_id text, second_habit_id text, verdict text
)
ON CONFLICT (machine, project, session, at) DO NOTHING`

const caseColumns = `CAST(id AS text) AS id, machine, project, session, at, asked, did, said, user_message, afterward,
    habit_id, second_habit_id, verdict, created_at, decided_at`

const listCasesQuery = `
SELECT ` + caseColumns + `
FROM habit_cases
WHERE deleted_at IS NULL
    AND (CAST(:habit_id AS text) IS NULL OR habit_id = CAST(:habit_id AS text))
    AND (NOT CAST(:no_habit AS boolean) OR habit_id IS NULL)
    AND (CAST(:verdict AS text) = '' OR verdict = CAST(:verdict AS text))
    AND (CAST(:before AS timestamptz) IS NULL OR (at, id) < (CAST(:before AS timestamptz), CAST(:before_id AS uuid)))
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
    decided_at = NULL,
    deleted_at = now()
WHERE id = CAST(:id AS uuid) AND deleted_at IS NULL`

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
        )) ORDER BY h.position, h.id),
        CAST('[]' AS jsonb)
    ) AS habits
    FROM habits h
) AS counts
ORDER BY w.first_day`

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
	signs, err := json.Marshal(text.Signs)
	if err != nil {
		return habits.Habit{}, domain.Error(err, "encode habit signs", slog.String("habit_id", id))
	}
	notThis, err := json.Marshal(text.NotThis)
	if err != nil {
		return habits.Habit{}, domain.Error(err, "encode habit exclusions", slog.String("habit_id", id))
	}
	query, args, err := r.db.BindNamed(updateHabitQuery, updateHabitArgs{
		ID:         id,
		Name:       text.Name,
		Definition: text.Definition,
		Instead:    text.Instead,
		Signs:      string(signs),
		NotThis:    string(notThis),
	})
	if err != nil {
		return habits.Habit{}, domain.Error(err, "bind update habit", slog.String("habit_id", id))
	}
	var rows []habitRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return habits.Habit{}, domain.Error(err, "update habit", slog.String("habit_id", id))
	}
	if len(rows) == 0 {
		return habits.Habit{}, domain.Error(domain.ErrNotFound, "habit not found", slog.String("habit_id", id))
	}
	return rows[0].toHabit()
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

func isInvalidText(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == invalidTextRepresentation
}
