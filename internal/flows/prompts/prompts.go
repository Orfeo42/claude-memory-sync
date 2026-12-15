package prompts

import (
	"embed"
	"log/slog"
	"path"
	"sort"
	"strings"

	"claude-memory-sync/internal/domain"
)

//go:embed *.md
var files embed.FS

func Names() []string {
	entries, err := files.ReadDir(".")
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, strings.TrimSuffix(entry.Name(), path.Ext(entry.Name())))
	}
	sort.Strings(names)
	return names
}

func Default(name string) (string, error) {
	data, err := files.ReadFile(name + ".md")
	if err != nil {
		return "", domain.Error(domain.ErrNotFound, "unknown prompt", slog.String("name", name))
	}
	return string(data), nil
}

const (
	legacyGlobalDir     = "global/"
	legacyNotesIndex    = "MEMORY.md"
	legacyInstructions  = "CLAUDE.md"
	legacySkillFile     = "SKILL.md"
	legacyMetadataType  = "metadata.type"
	legacyMetadataBlock = "metadata:"
	legacyRuleGlobs     = "paths:"
	legacyNotesDir      = "/memory/"
)

func LegacyTerms(content string) []string {
	terms := []string{
		legacyGlobalDir,
		legacyNotesIndex,
		legacyInstructions,
		legacySkillFile,
		legacyMetadataType,
		legacyMetadataBlock,
		legacyRuleGlobs,
		legacyNotesDir,
	}
	found := []string{}
	for _, term := range terms {
		if strings.Contains(content, term) {
			found = append(found, term)
		}
	}
	return found
}
