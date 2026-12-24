package flows

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDreamJudgeBlocked(t *testing.T) {
	judged := map[int]bool{1: true, 3: true}

	t.Run("OK blocks nothing", func(t *testing.T) {
		blocked, err := dreamJudgeBlocked(" OK \n", judged)
		require.NoError(t, err)
		assert.Empty(t, blocked)
	})

	t.Run("lines block the named ops", func(t *testing.T) {
		blocked, err := dreamJudgeBlocked("BLOCK 1: unsupported\n\nBLOCK 3: goes beyond\n", judged)
		require.NoError(t, err)
		assert.Equal(t, map[int]string{1: "BLOCK 1: unsupported", 3: "BLOCK 3: goes beyond"}, blocked)
	})

	t.Run("an op that was not judged is an error", func(t *testing.T) {
		_, err := dreamJudgeBlocked("BLOCK 2: nope", judged)
		require.ErrorIs(t, err, errDreamJudgeLines)
	})

	t.Run("free text is an error", func(t *testing.T) {
		_, err := dreamJudgeBlocked("OK, but check op 1", judged)
		require.ErrorIs(t, err, errDreamJudgeLines)
	})

	t.Run("an empty answer is an error", func(t *testing.T) {
		_, err := dreamJudgeBlocked("  ", judged)
		require.ErrorIs(t, err, errDreamJudgeLines)
	})

	t.Run("OK mixed with a block line is an error", func(t *testing.T) {
		_, err := dreamJudgeBlocked("OK\nBLOCK 1: x", judged)
		require.ErrorIs(t, err, errDreamJudgeLines)
	})
}
