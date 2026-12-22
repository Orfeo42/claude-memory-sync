package intake

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/gitutil/gittest"
)

func TestWriteHeld(t *testing.T) {
	ctx := context.Background()

	t.Run("round trip is sorted and deduplicated with the last reason winning", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)

		err := WriteHeld(ctx, reposDir, "client-a", "", []HeldFile{
			{Path: "projects/b/memory/z.md", Reason: "first"},
			{Path: "projects/a/memory/a.md", Reason: "alpha"},
			{Path: "projects/b/memory/z.md", Reason: "last"},
		})
		require.NoError(t, err)

		got, err := ReadHeld(ctx, clientRepo)
		require.NoError(t, err)
		assert.Equal(t, []HeldFile{
			{Path: "projects/a/memory/a.md", Reason: "alpha"},
			{Path: "projects/b/memory/z.md", Reason: "last"},
		}, got.Files)
	})

	t.Run("empty write deletes the ref", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)

		require.NoError(t, WriteHeld(ctx, reposDir, "client-a", "", []HeldFile{{Path: "p.md", Reason: "r"}}))
		written, err := gitRevParse(ctx, clientRepo, HeldRef)
		require.NoError(t, err)
		require.NoError(t, WriteHeld(ctx, reposDir, "client-a", written, nil))

		_, err = gitRevParse(ctx, clientRepo, HeldRef)
		require.Error(t, err)
	})

	t.Run("empty write with no ref is not an error", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		gittest.InitBareRepo(t, filepath.Join(reposDir, "clients", "client-a.git"))

		require.NoError(t, WriteHeld(ctx, reposDir, "client-a", "", []HeldFile{}))
	})

	t.Run("leaves the main branch and the marker untouched", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		head := gittest.CommitFiles(t, clientRepo, map[string]string{
			"global/CLAUDE.md": "v1",
		}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
		require.NoError(t, AdvanceMarker(ctx, reposDir, "client-a", head))

		require.NoError(t, WriteHeld(ctx, reposDir, "client-a", "", []HeldFile{{Path: "p.md", Reason: "r"}}))

		main, err := gitRevParse(ctx, clientRepo, "refs/heads/main")
		require.NoError(t, err)
		assert.Equal(t, head, main)

		marker, err := gitRevParse(ctx, clientRepo, MarkerRef)
		require.NoError(t, err)
		assert.Equal(t, head, marker)
	})

	t.Run("replaces the list when the ref is at the expected object", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		require.NoError(t, WriteHeld(ctx, reposDir, "client-a", "", []HeldFile{{Path: "a.md", Reason: "r"}}))
		before, err := gitRevParse(ctx, clientRepo, HeldRef)
		require.NoError(t, err)

		require.NoError(t, WriteHeld(ctx, reposDir, "client-a", before, []HeldFile{{Path: "b.md", Reason: "r"}}))

		got, err := ReadHeld(ctx, clientRepo)
		require.NoError(t, err)
		assert.Equal(t, []HeldFile{{Path: "b.md", Reason: "r"}}, got.Files)
		assert.NotEqual(t, before, got.Object)
	})

	t.Run("creating fails when the ref already exists", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		require.NoError(t, WriteHeld(ctx, reposDir, "client-a", "", []HeldFile{{Path: "a.md", Reason: "r"}}))
		before, err := gitRevParse(ctx, clientRepo, HeldRef)
		require.NoError(t, err)

		err = WriteHeld(ctx, reposDir, "client-a", "", []HeldFile{{Path: "b.md", Reason: "r"}})

		require.Error(t, err)
		after, err := gitRevParse(ctx, clientRepo, HeldRef)
		require.NoError(t, err)
		assert.Equal(t, before, after)
	})

	t.Run("replacing fails with a stale expected object", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		require.NoError(t, WriteHeld(ctx, reposDir, "client-a", "", []HeldFile{{Path: "a.md", Reason: "r"}}))
		stale, err := gitRevParse(ctx, clientRepo, HeldRef)
		require.NoError(t, err)
		require.NoError(t, WriteHeld(ctx, reposDir, "client-a", stale, []HeldFile{{Path: "b.md", Reason: "r"}}))
		before, err := gitRevParse(ctx, clientRepo, HeldRef)
		require.NoError(t, err)

		err = WriteHeld(ctx, reposDir, "client-a", stale, []HeldFile{{Path: "c.md", Reason: "r"}})

		require.Error(t, err)
		after, err := gitRevParse(ctx, clientRepo, HeldRef)
		require.NoError(t, err)
		assert.Equal(t, before, after)
	})

	t.Run("deleting fails with a stale expected object", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		require.NoError(t, WriteHeld(ctx, reposDir, "client-a", "", []HeldFile{{Path: "a.md", Reason: "r"}}))
		stale, err := gitRevParse(ctx, clientRepo, HeldRef)
		require.NoError(t, err)
		require.NoError(t, WriteHeld(ctx, reposDir, "client-a", stale, []HeldFile{{Path: "b.md", Reason: "r"}}))
		before, err := gitRevParse(ctx, clientRepo, HeldRef)
		require.NoError(t, err)

		err = WriteHeld(ctx, reposDir, "client-a", stale, nil)

		require.Error(t, err)
		after, err := gitRevParse(ctx, clientRepo, HeldRef)
		require.NoError(t, err)
		assert.Equal(t, before, after)
	})

	t.Run("empty write expecting no ref fails when the ref exists", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		require.NoError(t, WriteHeld(ctx, reposDir, "client-a", "", []HeldFile{{Path: "a.md", Reason: "r"}}))
		before, err := gitRevParse(ctx, clientRepo, HeldRef)
		require.NoError(t, err)

		err = WriteHeld(ctx, reposDir, "client-a", "", nil)

		require.Error(t, err)
		after, err := gitRevParse(ctx, clientRepo, HeldRef)
		require.NoError(t, err)
		assert.Equal(t, before, after)
	})
}

func TestReadHeld(t *testing.T) {
	ctx := context.Background()

	t.Run("no ref gives an empty non-nil slice", func(t *testing.T) {
		clientRepo := filepath.Join(t.TempDir(), "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)

		got, err := ReadHeld(ctx, clientRepo)
		require.NoError(t, err)
		assert.NotNil(t, got.Files)
		assert.Empty(t, got.Files)
	})

	t.Run("a ref pointing at corrupt json fails", func(t *testing.T) {
		clientRepo := filepath.Join(t.TempDir(), "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		blob, err := gitutil.RunInput(ctx, clientRepo, []byte("not json"), "hash-object", "-w", "--stdin")
		require.NoError(t, err)
		require.NoError(t, gitutil.Run(ctx, clientRepo, "update-ref", HeldRef, strings.TrimSpace(string(blob))))

		_, err = ReadHeld(ctx, clientRepo)
		require.ErrorIs(t, err, domain.ErrInternal)
	})

	t.Run("a wrong version fails", func(t *testing.T) {
		clientRepo := filepath.Join(t.TempDir(), "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		blob, err := gitutil.RunInput(ctx, clientRepo, []byte(`{"version":2,"files":[]}`), "hash-object", "-w", "--stdin")
		require.NoError(t, err)
		require.NoError(t, gitutil.Run(ctx, clientRepo, "update-ref", HeldRef, strings.TrimSpace(string(blob))))

		_, err = ReadHeld(ctx, clientRepo)
		require.ErrorIs(t, err, domain.ErrInternal)
	})

	t.Run("a missing repository fails", func(t *testing.T) {
		_, err := ReadHeld(ctx, filepath.Join(t.TempDir(), "absent.git"))
		require.Error(t, err)
	})

	t.Run("null files give an empty non-nil slice", func(t *testing.T) {
		clientRepo := filepath.Join(t.TempDir(), "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		blob, err := gitutil.RunInput(ctx, clientRepo, []byte(`{"version":1,"files":null}`), "hash-object", "-w", "--stdin")
		require.NoError(t, err)
		require.NoError(t, gitutil.Run(ctx, clientRepo, "update-ref", HeldRef, strings.TrimSpace(string(blob))))

		got, err := ReadHeld(ctx, clientRepo)
		require.NoError(t, err)
		assert.NotNil(t, got.Files)
		assert.Empty(t, got.Files)
	})

	t.Run("a child ref alone is not the held list", func(t *testing.T) {
		clientRepo := filepath.Join(t.TempDir(), "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		blob, err := gitutil.RunInput(ctx, clientRepo, []byte(`{"version":1,"files":[{"path":"c.md","reason":"r"}]}`), "hash-object", "-w", "--stdin")
		require.NoError(t, err)
		require.NoError(t, gitutil.Run(ctx, clientRepo, "update-ref", HeldRef+"/x", strings.TrimSpace(string(blob))))

		got, err := ReadHeld(ctx, clientRepo)
		require.NoError(t, err)
		assert.NotNil(t, got.Files)
		assert.Empty(t, got.Files)
	})

	t.Run("object is empty without a ref", func(t *testing.T) {
		clientRepo := filepath.Join(t.TempDir(), "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)

		got, err := ReadHeld(ctx, clientRepo)

		require.NoError(t, err)
		assert.Empty(t, got.Object)
		assert.Equal(t, []HeldFile{}, got.Files)
	})

	t.Run("object is the id the ref points at", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		require.NoError(t, WriteHeld(ctx, reposDir, "client-a", "", []HeldFile{{Path: "a.md", Reason: "r"}}))

		got, err := ReadHeld(ctx, clientRepo)

		require.NoError(t, err)
		object, err := gitRevParse(ctx, clientRepo, HeldRef)
		require.NoError(t, err)
		assert.Equal(t, object, got.Object)
	})
}
