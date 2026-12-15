package storemigrate_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/flows/prompts"
	"claude-memory-sync/internal/settings"
	"claude-memory-sync/internal/storemigrate"
	"claude-memory-sync/internal/synthsettings"
)

const (
	oldHashesFile      = "old_prompt_hashes.txt"
	promptsAtRewording = 19
	sha256HexLength    = 64
	hashLineFields     = 2
	unchangedPrompt    = "dream-facts-judge"
)

func promptSettings(overrides ...settings.Setting) *storemigrate.MockPromptSettings {
	return &storemigrate.MockPromptSettings{
		ListSettingsFunc: func(_ context.Context) ([]settings.Setting, error) {
			return overrides, nil
		},
		DeleteSettingFunc: func(_ context.Context, _, _ string) error {
			return nil
		},
	}
}

func override(value string) settings.Setting {
	return settings.Setting{Key: synthsettings.PromptKey(unchangedPrompt), Value: &value, Set: true}
}

func unchangedDefault(t *testing.T) string {
	t.Helper()

	content, err := prompts.Default(unchangedPrompt)
	require.NoError(t, err)
	return content
}

func TestOldPromptHashesFile(t *testing.T) {
	t.Run("lists every prompt of the rewording commit as hash and name", func(t *testing.T) {
		data, err := os.ReadFile(oldHashesFile)
		require.NoError(t, err)

		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		require.Len(t, lines, promptsAtRewording)
		for _, line := range lines {
			fields := strings.Fields(line)
			require.Len(t, fields, hashLineFields)
			assert.Len(t, fields[0], sha256HexLength)
			assert.NotEmpty(t, fields[1])
		}
	})
}

func TestResetUnchangedPromptOverrides(t *testing.T) {
	ctx := t.Context()

	t.Run("an override equal to the old default is deleted", func(t *testing.T) {
		store := promptSettings(override(unchangedDefault(t)))

		reset, err := storemigrate.ResetUnchangedPromptOverrides(ctx, store)

		require.NoError(t, err)
		assert.Equal(t, []string{unchangedPrompt}, reset)
		require.Len(t, store.DeleteSettingCalls(), 1)
		assert.Equal(t, synthsettings.PromptKey(unchangedPrompt), store.DeleteSettingCalls()[0].Key)
	})

	t.Run("a customised override is kept", func(t *testing.T) {
		store := promptSettings(override("my own prompt\n"))

		reset, err := storemigrate.ResetUnchangedPromptOverrides(ctx, store)

		require.NoError(t, err)
		assert.Empty(t, reset)
		assert.Empty(t, store.DeleteSettingCalls())
	})

	t.Run("no override deletes nothing", func(t *testing.T) {
		store := promptSettings()

		reset, err := storemigrate.ResetUnchangedPromptOverrides(ctx, store)

		require.NoError(t, err)
		assert.Empty(t, reset)
		assert.Empty(t, store.DeleteSettingCalls())
	})

	t.Run("an unset setting is ignored", func(t *testing.T) {
		unset := override(unchangedDefault(t))
		unset.Set = false
		store := promptSettings(unset)

		reset, err := storemigrate.ResetUnchangedPromptOverrides(ctx, store)

		require.NoError(t, err)
		assert.Empty(t, reset)
	})

	t.Run("a list failure is returned", func(t *testing.T) {
		store := promptSettings()
		store.ListSettingsFunc = func(_ context.Context) ([]settings.Setting, error) {
			return nil, domain.Error(domain.ErrUpstream, "down")
		}

		_, err := storemigrate.ResetUnchangedPromptOverrides(ctx, store)

		require.ErrorIs(t, err, domain.ErrUpstream)
	})

	t.Run("a delete failure is returned", func(t *testing.T) {
		store := promptSettings(override(unchangedDefault(t)))
		store.DeleteSettingFunc = func(_ context.Context, _, _ string) error {
			return domain.Error(domain.ErrUpstream, "down")
		}

		_, err := storemigrate.ResetUnchangedPromptOverrides(ctx, store)

		require.ErrorIs(t, err, domain.ErrUpstream)
	})
}
