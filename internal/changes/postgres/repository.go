package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
)

const invalidTextRepresentation = "22P02"

const changeColumns = `CAST(id AS text) AS id, CAST(run_id AS text) AS run_id, flow, kind, reason, summary,
    to_jsonb(paths) AS paths, commit_sha, created_at, undone_at, undo_sha`

const insertChangeQuery = `
INSERT INTO changes (run_id, flow, kind, reason, summary, paths, commit_sha)
VALUES (
    CAST(:run_id AS uuid), :flow, :kind, :reason, :summary,
    ARRAY(SELECT jsonb_array_elements_text(CAST(:paths AS jsonb))), :commit_sha
)
RETURNING ` + changeColumns

const getChangeQuery = `SELECT ` + changeColumns + ` FROM changes WHERE id = CAST(:id AS uuid)`

const listChangesQuery = `
SELECT ` + changeColumns + `
FROM changes
WHERE (CAST(:run_id AS uuid) IS NULL OR run_id = CAST(:run_id AS uuid))
    AND (CAST(:flow AS text) IS NULL OR flow = CAST(:flow AS text))
    AND (CAST(:undone AS boolean) IS NULL OR (undone_at IS NOT NULL) = CAST(:undone AS boolean))
    AND (CAST(:before AS timestamptz) IS NULL OR created_at < CAST(:before AS timestamptz))
ORDER BY created_at DESC, id
LIMIT :limit`

const markUndoneQuery = `
UPDATE changes SET
    undone_at = now(),
    undo_sha = :undo_sha
WHERE id = CAST(:id AS uuid) AND undone_at IS NULL
RETURNING ` + changeColumns

type Repository struct {
	db *sqlx.DB
}

var _ changes.Repository = (*Repository)(nil)

func New(db *sqlx.DB) *Repository {
	return &Repository{db: db}
}

func dbError(err error, msg string, attrs ...slog.Attr) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == invalidTextRepresentation {
		return domain.Error(domain.ErrNotFound, "change not found", attrs...)
	}
	return domain.Error(err, msg, attrs...)
}

func (r *Repository) CreateChange(ctx context.Context, n changes.NewChange) (changes.Change, error) {
	paths, err := json.Marshal(n.Paths)
	if err != nil {
		return changes.Change{}, domain.Error(err, "encode change paths", slog.String("flow", n.Flow))
	}

	query, args, err := r.db.BindNamed(insertChangeQuery, createArgs{
		RunID:     n.RunID,
		Flow:      n.Flow,
		Kind:      string(n.Kind),
		Reason:    n.Reason,
		Summary:   n.Summary,
		Paths:     string(paths),
		CommitSHA: n.CommitSHA,
	})
	if err != nil {
		return changes.Change{}, dbError(err, "bind create change", slog.String("flow", n.Flow))
	}
	var rows []changeRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return changes.Change{}, dbError(err, "create change", slog.String("flow", n.Flow))
	}
	if len(rows) == 0 {
		return changes.Change{}, domain.Error(domain.ErrInternal, "create change returned no row", slog.String("flow", n.Flow))
	}
	return rows[0].toChange()
}

func (r *Repository) GetChange(ctx context.Context, id string) (changes.Change, error) {
	query, args, err := r.db.BindNamed(getChangeQuery, idArgs{ID: id})
	if err != nil {
		return changes.Change{}, dbError(err, "bind get change", slog.String("change_id", id))
	}
	var rows []changeRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return changes.Change{}, dbError(err, "get change", slog.String("change_id", id))
	}
	if len(rows) == 0 {
		return changes.Change{}, domain.Error(domain.ErrNotFound, "change not found", slog.String("change_id", id))
	}
	return rows[0].toChange()
}

func (r *Repository) ListChanges(ctx context.Context, f changes.ListFilter) ([]changes.Change, error) {
	query, args, err := r.db.BindNamed(listChangesQuery, listArgs{
		RunID:  f.RunID,
		Flow:   f.Flow,
		Undone: f.Undone,
		Before: f.Before,
		Limit:  f.Limit,
	})
	if err != nil {
		return nil, dbError(err, "bind list changes")
	}
	var rows []changeRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, dbError(err, "list changes")
	}

	list := make([]changes.Change, 0, len(rows))
	for _, row := range rows {
		change, err := row.toChange()
		if err != nil {
			return nil, err
		}
		list = append(list, change)
	}
	return list, nil
}

func (r *Repository) MarkUndone(ctx context.Context, u changes.Undo) (changes.Change, error) {
	query, args, err := r.db.BindNamed(markUndoneQuery, undoArgs{ID: u.ID, UndoSHA: u.UndoSHA})
	if err != nil {
		return changes.Change{}, dbError(err, "bind mark undone", slog.String("change_id", u.ID))
	}
	var rows []changeRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return changes.Change{}, dbError(err, "mark change undone", slog.String("change_id", u.ID))
	}
	if len(rows) > 0 {
		return rows[0].toChange()
	}

	if _, err := r.GetChange(ctx, u.ID); err != nil {
		return changes.Change{}, err
	}
	return changes.Change{}, domain.Error(domain.ErrConflict, "change already undone", slog.String("change_id", u.ID))
}
