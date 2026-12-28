package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/startup"
)

func Open(ctx context.Context, databaseURL string) (*sqlx.DB, error) {
	config, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return nil, domain.Error(domain.ErrValidation, "PIPELINE_DATABASE_URL cannot be used, the reason is hidden because it can contain the password")
	}
	db := sqlx.NewDb(stdlib.OpenDB(*config), "pgx")
	if err := startup.WaitFor(ctx, "pipeline database", db.PingContext); err != nil {
		return nil, errors.Join(domain.Error(err, "ping pipeline database"), db.Close())
	}
	return db, nil
}
