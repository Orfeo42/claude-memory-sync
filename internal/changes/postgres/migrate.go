package postgres

import (
	"context"
	"embed"
	"io/fs"

	"github.com/jmoiron/sqlx"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"

	"claude-memory-sync/internal/domain"
)

const versionTable = "goose_changes_version"

//go:embed migrations/*.sql
var migrationsFS embed.FS

func newProvider(db *sqlx.DB) (*goose.Provider, error) {
	fsys, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return nil, domain.Error(err, "open embedded changes migrations")
	}
	store, err := database.NewStore(database.DialectPostgres, versionTable)
	if err != nil {
		return nil, domain.Error(err, "create changes migration store")
	}
	provider, err := goose.NewProvider(goose.DialectCustom, db.DB, fsys, goose.WithStore(store))
	if err != nil {
		return nil, domain.Error(err, "create changes migration provider")
	}
	return provider, nil
}

func Migrate(ctx context.Context, db *sqlx.DB) error {
	provider, err := newProvider(db)
	if err != nil {
		return err
	}
	if _, err := provider.Up(ctx); err != nil {
		return domain.Error(err, "apply changes migrations")
	}
	return nil
}
