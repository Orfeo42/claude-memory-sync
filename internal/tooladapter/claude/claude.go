package claude

import (
	"log/slog"
	"path"
	"slices"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/tooladapter"
)

const (
	toolName     = "claude"
	indexContent = "# Memory index\n"
)

type Adapter struct{}

var _ tooladapter.Adapter = Adapter{}

func New() Adapter {
	return Adapter{}
}

func (Adapter) Tool() string {
	return toolName
}

func (Adapter) ToKnowledge(file tooladapter.File) ([]tooladapter.Entry, error) {
	place, err := placeToolPath(file.Path)
	if err != nil {
		return nil, err
	}
	if place.kind == layout.KindNotesIndex {
		return []tooladapter.Entry{}, nil
	}
	content := contentToKnowledge(place.kind, string(file.Content))
	return []tooladapter.Entry{{Path: place.storePath, Content: []byte(content)}}, nil
}

func (Adapter) FromKnowledge(entries []tooladapter.Entry) ([]tooladapter.File, error) {
	files := []tooladapter.File{}
	seen := map[string]bool{}
	projects := map[string]bool{}
	for _, entry := range entries {
		if seen[entry.Path] {
			return nil, domain.Error(tooladapter.ErrMalformed, "duplicate entry", slog.String("path", entry.Path))
		}
		seen[entry.Path] = true
		place := layout.Classify(entry.Path)
		toolPath, ok := toolPathFor(place)
		if !ok {
			continue
		}
		content, err := contentFromKnowledge(place.Kind, string(entry.Content))
		if err != nil {
			return nil, domain.Error(err, "convert entry failed", slog.String("path", entry.Path))
		}
		files = append(files, tooladapter.File{Path: toolPath, Content: []byte(content)})
		if place.Kind == layout.KindNote {
			projects[place.Project] = true
		}
	}
	for project := range projects {
		indexPath := path.Join(projectsDirName, project, notesDirName, notesIndexName)
		files = append(files, tooladapter.File{Path: indexPath, Content: []byte(indexContent)})
	}
	slices.SortFunc(files, func(a, b tooladapter.File) int {
		return strings.Compare(a.Path, b.Path)
	})
	return files, nil
}

func contentToKnowledge(kind layout.Kind, content string) string {
	switch kind {
	case layout.KindRule:
		return frontmatterToNeutral(content, true)
	case layout.KindSkill, layout.KindAgent, layout.KindNote:
		return frontmatterToNeutral(content, false)
	case layout.KindTopic:
		return frontmatterToNeutral(linksToKnowledge(content), false)
	default:
		return content
	}
}

func contentFromKnowledge(kind layout.Kind, content string) (string, error) {
	switch kind {
	case layout.KindRule:
		return frontmatterFromNeutral(content, true)
	case layout.KindSkill, layout.KindAgent, layout.KindNote:
		return frontmatterFromNeutral(content, false)
	case layout.KindTopic:
		converted, err := frontmatterFromNeutral(content, false)
		return linksFromKnowledge(converted), err
	default:
		return content, nil
	}
}
