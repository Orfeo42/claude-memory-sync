package claude

import (
	"log/slog"
	"path"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinelayout"
	"claude-memory-sync/internal/tooladapter"
)

const (
	pathSeparator = "/"
	notesIndex    = layout.Kind("claude-notes-index")
)

type placement struct {
	kind      layout.Kind
	storePath string
}

func placeToolPath(toolPath string) (placement, error) {
	place, ok := lookupToolPath(toolPath)
	if !ok {
		return placement{}, domain.Error(tooladapter.ErrUnknownPath, "place tool path failed", slog.String("path", toolPath))
	}
	return place, nil
}

func lookupToolPath(toolPath string) (placement, bool) {
	if !machinelayout.WellFormed(toolPath) {
		return placement{}, false
	}
	switch {
	case toolPath == machinelayout.Instructions():
		return placement{kind: layout.KindInstructions, storePath: layout.Instructions()}, true
	case machinelayout.Within(toolPath, machinelayout.RulesDir()):
		return placeFlat(layout.Rule(withoutDir(toolPath, machinelayout.RulesDir())), layout.KindRule)
	case machinelayout.Within(toolPath, machinelayout.AgentsDir()):
		return placeFlat(layout.Agent(withoutDir(toolPath, machinelayout.AgentsDir())), layout.KindAgent)
	case machinelayout.Within(toolPath, machinelayout.SkillsDir()):
		return placeSkill(withoutDir(toolPath, machinelayout.SkillsDir()))
	case machinelayout.IsTopicsIndex(toolPath):
		return placement{kind: layout.KindTopicsIndex, storePath: layout.TopicsIndex()}, true
	case machinelayout.IsTopicPage(toolPath):
		slug := strings.TrimSuffix(path.Base(toolPath), path.Ext(toolPath))
		return placement{kind: layout.KindTopic, storePath: layout.Topic(slug)}, true
	}
	return placeProject(toolPath)
}

func withoutDir(toolPath, dir string) string {
	return strings.TrimPrefix(toolPath, dir+pathSeparator)
}

func placeFlat(storePath string, kind layout.Kind) (placement, bool) {
	if layout.Classify(storePath).Kind != kind {
		return placement{}, false
	}
	return placement{kind: kind, storePath: storePath}, true
}

func placeSkill(rest string) (placement, bool) {
	name, rel, found := strings.Cut(rest, pathSeparator)
	if !found {
		return placement{}, false
	}
	if rel == machinelayout.SkillFileName() {
		return placement{kind: layout.KindSkill, storePath: layout.Skill(name)}, true
	}
	if strings.EqualFold(rel, layout.SkillFileName()) {
		return placement{}, false
	}
	return placement{kind: layout.KindSkillFile, storePath: layout.SkillFile(name, rel)}, true
}

func placeProject(toolPath string) (placement, bool) {
	project := path.Base(path.Dir(path.Dir(toolPath)))
	if toolPath == machinelayout.NotesIndex(project) {
		return placement{kind: notesIndex}, true
	}
	note, ok := machinelayout.NoteFile(toolPath)
	if !ok {
		return placement{}, false
	}
	return placement{kind: layout.KindNote, storePath: layout.Note(note.Project, note.File)}, true
}

func toolPathFor(place layout.Place) (string, bool) {
	switch place.Kind {
	case layout.KindInstructions:
		return machinelayout.Instructions(), true
	case layout.KindRule:
		return path.Join(machinelayout.RulesDir(), place.File), true
	case layout.KindSkill:
		return path.Join(machinelayout.SkillsDir(), place.Name, machinelayout.SkillFileName()), true
	case layout.KindSkillFile:
		return path.Join(machinelayout.SkillsDir(), place.Name, place.File), true
	case layout.KindAgent:
		return path.Join(machinelayout.AgentsDir(), place.File), true
	case layout.KindNote:
		return machinelayout.Note(place.Project, place.File), true
	case layout.KindTopic:
		return path.Join(machinelayout.TopicsDir(), place.File), true
	case layout.KindTopicsIndex:
		return machinelayout.TopicsIndex(), true
	default:
		return "", false
	}
}
