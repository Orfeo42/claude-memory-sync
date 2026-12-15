package storemigrate

import (
	"context"
	_ "embed"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/settings"
	"claude-memory-sync/internal/synthsettings"
)

//go:embed old_prompt_hashes.txt
var oldPromptHashes string

//go:generate go tool moq -out prompts_mock.go . PromptSettings:MockPromptSettings
type PromptSettings interface {
	ListSettings(ctx context.Context) ([]settings.Setting, error)
	DeleteSetting(ctx context.Context, key, actor string) error
}

func oldPromptHashesByName() map[string]string {
	hashes := map[string]string{}
	for line := range strings.SplitSeq(oldPromptHashes, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 {
			hashes[fields[1]] = fields[0]
		}
	}
	return hashes
}

func ResetUnchangedPromptOverrides(ctx context.Context, promptSettings PromptSettings) ([]string, error) {
	all, err := promptSettings.ListSettings(ctx)
	if err != nil {
		return nil, domain.WrapError(err, slog.String("operation", "list_settings"))
	}
	byKey := make(map[string]settings.Setting, len(all))
	for _, setting := range all {
		byKey[setting.Key] = setting
	}

	hashes := oldPromptHashesByName()
	var reset []string
	for _, name := range slices.Sorted(maps.Keys(hashes)) {
		key := synthsettings.PromptKey(name)
		override, ok := byKey[key]
		if !ok || !override.Set || override.Value == nil {
			continue
		}
		if pipeline.ContentSHA256([]byte(*override.Value)) != hashes[name] {
			continue
		}
		if err := promptSettings.DeleteSetting(ctx, key, migrationActor); err != nil {
			return reset, domain.WrapError(err, slog.String("key", key))
		}
		reset = append(reset, name)
	}
	return reset, nil
}
