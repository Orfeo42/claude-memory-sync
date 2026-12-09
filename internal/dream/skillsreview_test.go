package dream

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSkillsReview(t *testing.T) {
	t.Run("a missing file means never reviewed", func(t *testing.T) {
		got, err := LoadSkillsReview(filepath.Join(t.TempDir(), SkillsReviewFile))
		require.NoError(t, err)
		assert.True(t, got.IsZero())
	})

	t.Run("the time round trips in UTC", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "state", SkillsReviewFile)
		at := time.Date(2026, 3, 4, 5, 6, 7, 0, time.FixedZone("x", 3600))

		require.NoError(t, SaveSkillsReview(path, at))

		got, err := LoadSkillsReview(path)
		require.NoError(t, err)
		assert.True(t, at.Equal(got))
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.JSONEq(t, `{"reviewed_at":"2026-03-04T04:06:07Z"}`, string(raw))
		assert.NoFileExists(t, path+rulesRetrySuffix)
	})

	t.Run("a corrupt file is an error", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), SkillsReviewFile)
		require.NoError(t, os.WriteFile(path, []byte("{"), 0o600))

		_, err := LoadSkillsReview(path)
		require.Error(t, err)
	})
}
