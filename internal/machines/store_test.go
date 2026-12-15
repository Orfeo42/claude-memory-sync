package machines

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
)

var baseTime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func newStore(t *testing.T) Store {
	t.Helper()
	return Store{Path: filepath.Join(t.TempDir(), "state", "machines.json")}
}

func writeCorrupt(t *testing.T, s Store, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(s.Path), 0o700))
	require.NoError(t, os.WriteFile(s.Path, []byte(content), 0o600))
}

func TestValidName(t *testing.T) {
	t.Run("accepts a machine name", func(t *testing.T) {
		assert.True(t, ValidName("alpha-pc"))
	})
	t.Run("rejects empty", func(t *testing.T) {
		assert.False(t, ValidName(""))
	})
	t.Run("rejects path characters", func(t *testing.T) {
		assert.False(t, ValidName("../alpha"))
		assert.False(t, ValidName("alpha pc"))
	})
}

func TestIssue(t *testing.T) {
	ctx := context.Background()

	t.Run("creates a machine with a prefixed token", func(t *testing.T) {
		s := newStore(t)
		issued, err := s.Issue(ctx, "alpha-pc", baseTime)
		require.NoError(t, err)
		assert.Equal(t, "alpha-pc", issued.Machine.Name)
		assert.Len(t, issued.Machine.ID, 32)
		assert.Equal(t, baseTime, issued.Machine.CreatedAt)
		assert.Nil(t, issued.Machine.RotatedAt)
		assert.True(t, strings.HasPrefix(issued.Token, "cms_"))
		assert.Len(t, issued.Token, len("cms_")+43)
	})
	t.Run("rejects an invalid name", func(t *testing.T) {
		_, err := newStore(t).Issue(ctx, "bad name", baseTime)
		require.ErrorIs(t, err, domain.ErrValidation)
	})
	t.Run("never stores the token", func(t *testing.T) {
		s := newStore(t)
		issued, err := s.Issue(ctx, "alpha-pc", baseTime)
		require.NoError(t, err)
		data, err := os.ReadFile(s.Path)
		require.NoError(t, err)
		assert.NotContains(t, string(data), issued.Token)
		assert.Contains(t, string(data), "token_sha256")
	})
	t.Run("file and directory modes", func(t *testing.T) {
		s := newStore(t)
		_, err := s.Issue(ctx, "alpha-pc", baseTime)
		require.NoError(t, err)
		info, err := os.Stat(s.Path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
		dirInfo, err := os.Stat(filepath.Dir(s.Path))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm())
	})
	t.Run("rotation keeps id and replaces the token", func(t *testing.T) {
		s := newStore(t)
		first, err := s.Issue(ctx, "alpha-pc", baseTime)
		require.NoError(t, err)
		later := baseTime.Add(time.Hour)
		second, err := s.Issue(ctx, "alpha-pc", later)
		require.NoError(t, err)
		assert.Equal(t, first.Machine.ID, second.Machine.ID)
		assert.Equal(t, first.Machine.CreatedAt, second.Machine.CreatedAt)
		require.NotNil(t, second.Machine.RotatedAt)
		assert.Equal(t, later, *second.Machine.RotatedAt)
		assert.NotEqual(t, first.Token, second.Token)

		_, err = s.Authenticate(ctx, first.Token)
		require.ErrorIs(t, err, domain.ErrUnauthorized)
		got, err := s.Authenticate(ctx, second.Token)
		require.NoError(t, err)
		assert.Equal(t, first.Machine.ID, got.ID)
	})
	t.Run("issue after revoke creates a new id", func(t *testing.T) {
		s := newStore(t)
		first, err := s.Issue(ctx, "alpha-pc", baseTime)
		require.NoError(t, err)
		require.NoError(t, s.Revoke(ctx, first.Machine.ID, baseTime))
		second, err := s.Issue(ctx, "alpha-pc", baseTime.Add(time.Hour))
		require.NoError(t, err)
		assert.NotEqual(t, first.Machine.ID, second.Machine.ID)
		list, err := s.List(ctx)
		require.NoError(t, err)
		assert.Len(t, list, 2)
	})
	t.Run("stores times in UTC", func(t *testing.T) {
		s := newStore(t)
		zone := time.FixedZone("test", 3600)
		issued, err := s.Issue(ctx, "alpha-pc", baseTime.In(zone))
		require.NoError(t, err)
		assert.Equal(t, time.UTC, issued.Machine.CreatedAt.Location())
	})
	t.Run("corrupt file fails", func(t *testing.T) {
		s := newStore(t)
		writeCorrupt(t, s, "{not json")
		_, err := s.Issue(ctx, "alpha-pc", baseTime)
		require.ErrorIs(t, err, domain.ErrInternal)
	})
	t.Run("concurrent issues for different names all persist", func(t *testing.T) {
		s := newStore(t)
		const workers = 8
		var wg sync.WaitGroup
		errs := make(chan error, workers)
		for i := range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := s.Issue(ctx, fmt.Sprintf("machine-%d", i), baseTime)
				errs <- err
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			require.NoError(t, err)
		}
		list, err := s.List(ctx)
		require.NoError(t, err)
		assert.Len(t, list, workers)
	})
}

func TestRevoke(t *testing.T) {
	ctx := context.Background()

	t.Run("revokes a machine and rejects its token", func(t *testing.T) {
		s := newStore(t)
		issued, err := s.Issue(ctx, "alpha-pc", baseTime)
		require.NoError(t, err)
		later := baseTime.Add(time.Hour)
		require.NoError(t, s.Revoke(ctx, issued.Machine.ID, later))
		_, err = s.Authenticate(ctx, issued.Token)
		require.ErrorIs(t, err, domain.ErrUnauthorized)
		list, err := s.List(ctx)
		require.NoError(t, err)
		require.Len(t, list, 1)
		require.NotNil(t, list[0].RevokedAt)
		assert.Equal(t, later, *list[0].RevokedAt)
	})
	t.Run("unknown id is not found", func(t *testing.T) {
		err := newStore(t).Revoke(ctx, "missing", baseTime)
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
	t.Run("already revoked keeps the first time", func(t *testing.T) {
		s := newStore(t)
		issued, err := s.Issue(ctx, "alpha-pc", baseTime)
		require.NoError(t, err)
		first := baseTime.Add(time.Hour)
		require.NoError(t, s.Revoke(ctx, issued.Machine.ID, first))
		require.NoError(t, s.Revoke(ctx, issued.Machine.ID, first.Add(time.Hour)))
		list, err := s.List(ctx)
		require.NoError(t, err)
		require.NotNil(t, list[0].RevokedAt)
		assert.Equal(t, first, *list[0].RevokedAt)
	})
	t.Run("corrupt file fails", func(t *testing.T) {
		s := newStore(t)
		writeCorrupt(t, s, "{not json")
		require.ErrorIs(t, s.Revoke(ctx, "x", baseTime), domain.ErrInternal)
	})
}

func TestAuthenticate(t *testing.T) {
	ctx := context.Background()

	t.Run("two machines authenticate as themselves", func(t *testing.T) {
		s := newStore(t)
		alpha, err := s.Issue(ctx, "alpha-pc", baseTime)
		require.NoError(t, err)
		beta, err := s.Issue(ctx, "beta-laptop", baseTime)
		require.NoError(t, err)
		got, err := s.Authenticate(ctx, alpha.Token)
		require.NoError(t, err)
		assert.Equal(t, "alpha-pc", got.Name)
		got, err = s.Authenticate(ctx, beta.Token)
		require.NoError(t, err)
		assert.Equal(t, "beta-laptop", got.Name)
	})
	t.Run("empty token is unauthorized", func(t *testing.T) {
		_, err := newStore(t).Authenticate(ctx, "")
		require.ErrorIs(t, err, domain.ErrUnauthorized)
	})
	t.Run("unknown token is unauthorized with a static message", func(t *testing.T) {
		s := newStore(t)
		_, err := s.Issue(ctx, "alpha-pc", baseTime)
		require.NoError(t, err)
		_, err = s.Authenticate(ctx, "cms_unknown")
		require.ErrorIs(t, err, domain.ErrUnauthorized)
		assert.NotContains(t, err.Error(), "cms_unknown")
	})
	t.Run("missing file is unauthorized", func(t *testing.T) {
		_, err := newStore(t).Authenticate(ctx, "cms_x")
		require.ErrorIs(t, err, domain.ErrUnauthorized)
	})
	t.Run("corrupt file fails", func(t *testing.T) {
		s := newStore(t)
		writeCorrupt(t, s, "{not json")
		_, err := s.Authenticate(ctx, "cms_x")
		require.ErrorIs(t, err, domain.ErrInternal)
	})
	t.Run("unknown version fails with the path", func(t *testing.T) {
		s := newStore(t)
		writeCorrupt(t, s, `{"version":2,"machines":[]}`)
		_, err := s.Authenticate(ctx, "cms_x")
		require.ErrorIs(t, err, domain.ErrInternal)
		assert.Contains(t, fmt.Sprint(domain.ErrorAttrs(err)), s.Path)
	})
}

func TestList(t *testing.T) {
	ctx := context.Background()

	t.Run("missing file is an empty non-nil list", func(t *testing.T) {
		list, err := newStore(t).List(ctx)
		require.NoError(t, err)
		assert.NotNil(t, list)
		assert.Empty(t, list)
	})
	t.Run("sorted by name then creation time", func(t *testing.T) {
		s := newStore(t)
		_, err := s.Issue(ctx, "beta-laptop", baseTime)
		require.NoError(t, err)
		old, err := s.Issue(ctx, "alpha-pc", baseTime)
		require.NoError(t, err)
		require.NoError(t, s.Revoke(ctx, old.Machine.ID, baseTime))
		_, err = s.Issue(ctx, "alpha-pc", baseTime.Add(time.Hour))
		require.NoError(t, err)
		list, err := s.List(ctx)
		require.NoError(t, err)
		require.Len(t, list, 3)
		assert.Equal(t, old.Machine.ID, list[0].ID)
		assert.Equal(t, "alpha-pc", list[1].Name)
		assert.Equal(t, "beta-laptop", list[2].Name)
	})
	t.Run("json output has no hash field", func(t *testing.T) {
		s := newStore(t)
		_, err := s.Issue(ctx, "alpha-pc", baseTime)
		require.NoError(t, err)
		list, err := s.List(ctx)
		require.NoError(t, err)
		data, err := json.Marshal(list)
		require.NoError(t, err)
		assert.NotContains(t, string(data), "sha256")
		assert.NotContains(t, string(data), "token")
	})
	t.Run("corrupt file fails", func(t *testing.T) {
		s := newStore(t)
		writeCorrupt(t, s, "{not json")
		_, err := s.List(ctx)
		require.ErrorIs(t, err, domain.ErrInternal)
	})
}
