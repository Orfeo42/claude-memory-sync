package postgres

import (
	"context"
	"flag"
	"fmt"
	"os"
	"testing"
	"time"

	"claude-memory-sync/internal/layout"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"claude-memory-sync/internal/changes"
)

var testDB *sqlx.DB

const testSHA = "0123456789abcdef0123456789abcdef01234567"

func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		os.Exit(m.Run())
	}
	os.Exit(runWithContainer(m))
}

func runWithContainer(m *testing.M) int {
	ctx := context.Background()
	container, err := postgres.Run(ctx, "postgres:18-alpine",
		postgres.WithDatabase("pipeline"),
		postgres.WithUsername("pipeline"),
		postgres.WithPassword("pipeline"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start postgres container: %v\n", err)
		return 1
	}

	code := runWithDB(ctx, m, container)
	if err := container.Terminate(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "terminate postgres container: %v\n", err)
	}
	return code
}

func runWithDB(ctx context.Context, m *testing.M, container *postgres.PostgresContainer) int {
	url, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintf(os.Stderr, "connection string: %v\n", err)
		return 1
	}
	db, err := sqlx.ConnectContext(ctx, "pgx", url)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open database: %v\n", err)
		return 1
	}
	testDB = db

	if err := Migrate(ctx, db); err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		return 1
	}
	code := m.Run()
	if err := db.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "close database: %v\n", err)
	}
	return code
}

func setup(ctx context.Context, t *testing.T) *Repository {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test needs postgres")
	}
	_, err := testDB.ExecContext(ctx, "TRUNCATE changes RESTART IDENTITY")
	require.NoError(t, err)
	return New(testDB)
}

func newChange(runID, flow string) changes.NewChange {
	return changes.NewChange{
		RunID:     runID,
		Flow:      flow,
		Kind:      changes.KindMerged,
		Reason:    "duplicate",
		Summary:   "merged a and b",
		Paths:     []string{layout.Rule("a.md"), layout.Note("x", "b.md")},
		CommitSHA: testSHA,
	}
}

func mustCreate(ctx context.Context, t *testing.T, repo *Repository, runID, flow string) changes.Change {
	t.Helper()
	change, err := repo.CreateChange(ctx, newChange(runID, flow))
	require.NoError(t, err)
	return change
}

type backdateArgs struct {
	ID      string  `db:"id"`
	Seconds float64 `db:"seconds"`
}

func backdateCreated(ctx context.Context, t *testing.T, id string, age time.Duration) {
	t.Helper()
	_, err := testDB.NamedExecContext(ctx,
		"UPDATE changes SET created_at = now() - make_interval(secs => CAST(:seconds AS double precision)) WHERE id = CAST(:id AS uuid)",
		backdateArgs{ID: id, Seconds: age.Seconds()})
	require.NoError(t, err)
}
