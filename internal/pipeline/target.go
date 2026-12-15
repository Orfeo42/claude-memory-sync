package pipeline

import (
	pathpkg "path"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
)

const (
	markdownSuffix = ".md"
)

func ValidateTarget(p string) error {
	if p == "" {
		return domain.Error(domain.ErrValidation, "proposal path is empty")
	}
	if strings.Contains(p, "..") || pathpkg.IsAbs(p) || pathpkg.Clean(p) != p {
		return domain.Error(domain.ErrValidation, "proposal path is unsafe")
	}

	switch {
	case p == layout.Instructions():
		return nil
	case layout.Within(p, layout.RulesDir()):
		return requireMarkdown(p)
	case layout.Within(p, layout.SkillsDir()), layout.Within(p, layout.AgentsDir()):
		return nil
	case layout.Classify(p).Kind == layout.KindNote:
		return nil
	default:
		return domain.Error(domain.ErrValidation, "proposal path is not in an allowed location")
	}
}

func requireMarkdown(p string) error {
	if !strings.HasSuffix(p, markdownSuffix) {
		return domain.Error(domain.ErrValidation, "proposal path requires .md extension")
	}
	return nil
}
