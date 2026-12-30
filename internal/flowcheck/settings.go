package flowcheck

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/synthsettings"
)

const promptExtension = ".md"

type Param struct {
	Key   string
	Value string
}

type Overrides struct {
	PromptsDir string
	Params     []Param
}

func NewSettings(ctx context.Context, overrides Overrides) (*synthsettings.Service, error) {
	service := synthsettings.New(&settingsStore{values: map[string]string{}}, "")
	if overrides.PromptsDir != "" {
		if err := setPrompts(ctx, service, overrides.PromptsDir); err != nil {
			return nil, err
		}
	}
	for _, param := range overrides.Params {
		if _, err := service.SetParam(ctx, param.Key, param.Value); err != nil {
			return nil, domain.WrapError(err, slog.String("param", param.Key))
		}
	}
	return service, nil
}

func setPrompts(ctx context.Context, service *synthsettings.Service, dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return domain.Error(err, "read prompts directory failed", slog.String("dir", dir))
	}
	found := 0
	for _, entry := range entries {
		name, isPrompt := strings.CutSuffix(entry.Name(), promptExtension)
		if !isPrompt || entry.IsDir() {
			continue
		}
		content, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return domain.Error(err, "read prompt file failed", slog.String("file", entry.Name()))
		}
		if _, err := service.SetPrompt(ctx, name, string(content)); err != nil {
			return domain.WrapError(err, slog.String("file", entry.Name()))
		}
		found++
	}
	if found == 0 {
		return domain.Error(domain.ErrValidation, "prompts directory has no prompt file", slog.String("dir", dir))
	}
	return nil
}
