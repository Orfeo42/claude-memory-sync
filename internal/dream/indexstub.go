package dream

import (
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/guardrails"
	"claude-memory-sync/internal/layout"
)

func StubIndexes(workDir string) ([]string, error) {
	matches, err := filepath.Glob(filepath.Join(workDir, filepath.FromSlash(layout.NotesIndex("*"))))
	if err != nil {
		return nil, domain.Error(err, "list memory indexes failed")
	}

	changed := []string{}
	for _, match := range matches {
		content, err := os.ReadFile(match)
		if err != nil {
			return nil, domain.Error(err, "read memory index failed", slog.String("path", match))
		}
		if string(content) == guardrails.IndexStub {
			continue
		}
		if err := guardrails.WriteIndexStub(filepath.Dir(match)); err != nil {
			return nil, domain.Error(err, "write memory index stub failed", slog.String("path", match))
		}
		rel, err := filepath.Rel(workDir, match)
		if err != nil {
			return nil, domain.Error(err, "relative index path failed", slog.String("path", match))
		}
		changed = append(changed, path.Clean(filepath.ToSlash(rel)))
	}

	slices.Sort(changed)
	return changed, nil
}
