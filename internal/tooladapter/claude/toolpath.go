package claude

import (
	"log/slog"
	"path"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/tooladapter"
)

const (
	sharedDirName    = "global"
	instructionsName = "CLAUDE.md"
	rulesDirName     = "rules"
	skillsDirName    = "skills"
	skillFileName    = "SKILL.md"
	agentsDirName    = "agents"
	projectsDirName  = "projects"
	notesDirName     = "memory"
	notesIndexName   = "MEMORY.md"
	topicsDirName    = "topics"
	topicsIndexName  = "INDEX.md"
	markdownSuffix   = ".md"
	pathSeparator    = "/"
)

const (
	flatDepth        = 3
	skillMinDepth    = 4
	noteDepth        = 4
	instructionDepth = 2
	topicDepth       = 2
)

type placement struct {
	kind      layout.Kind
	storePath string
}

func placeToolPath(toolPath string) (placement, error) {
	place, ok := lookupToolPath(strings.Split(toolPath, pathSeparator))
	if !ok {
		return placement{}, domain.Error(tooladapter.ErrUnknownPath, "place tool path failed", slog.String("path", toolPath))
	}
	return place, nil
}

func lookupToolPath(segments []string) (placement, bool) {
	for _, segment := range segments {
		if segment == "" || segment == "." || segment == ".." {
			return placement{}, false
		}
	}
	switch segments[0] {
	case sharedDirName:
		return placeShared(segments)
	case projectsDirName:
		return placeProject(segments)
	case topicsDirName:
		return placeTopic(segments)
	}
	return placement{}, false
}

func isMarkdown(name string) bool {
	return strings.HasSuffix(name, markdownSuffix)
}

func placeShared(segments []string) (placement, bool) {
	if len(segments) == instructionDepth && segments[1] == instructionsName {
		return placement{kind: layout.KindInstructions, storePath: layout.Instructions()}, true
	}
	if len(segments) < flatDepth {
		return placement{}, false
	}
	switch segments[1] {
	case rulesDirName:
		return placeFlat(segments, layout.KindRule, layout.Rule(segments[2]))
	case agentsDirName:
		return placeFlat(segments, layout.KindAgent, layout.Agent(segments[2]))
	case skillsDirName:
		return placeSkill(segments)
	}
	return placement{}, false
}

func placeFlat(segments []string, kind layout.Kind, storePath string) (placement, bool) {
	if len(segments) != flatDepth || !isMarkdown(segments[2]) {
		return placement{}, false
	}
	return placement{kind: kind, storePath: storePath}, true
}

func placeSkill(segments []string) (placement, bool) {
	if len(segments) < skillMinDepth {
		return placement{}, false
	}
	if len(segments) == skillMinDepth && segments[3] == skillFileName {
		return placement{kind: layout.KindSkill, storePath: layout.Skill(segments[2])}, true
	}
	rel := strings.Join(segments[3:], pathSeparator)
	return placement{kind: layout.KindSkillFile, storePath: layout.SkillFile(segments[2], rel)}, true
}

func placeProject(segments []string) (placement, bool) {
	if len(segments) != noteDepth || segments[2] != notesDirName || !isMarkdown(segments[3]) {
		return placement{}, false
	}
	if segments[3] == notesIndexName {
		return placement{kind: layout.KindNotesIndex, storePath: layout.NotesIndex(segments[1])}, true
	}
	return placement{kind: layout.KindNote, storePath: layout.Note(segments[1], segments[3])}, true
}

func placeTopic(segments []string) (placement, bool) {
	if len(segments) != topicDepth || !isMarkdown(segments[1]) {
		return placement{}, false
	}
	if segments[1] == topicsIndexName {
		return placement{kind: layout.KindTopicsIndex, storePath: layout.TopicsIndex()}, true
	}
	return placement{kind: layout.KindTopic, storePath: layout.Topic(strings.TrimSuffix(segments[1], markdownSuffix))}, true
}

func toolPathFor(place layout.Place) (string, bool) {
	switch place.Kind {
	case layout.KindInstructions:
		return path.Join(sharedDirName, instructionsName), true
	case layout.KindRule:
		return path.Join(sharedDirName, rulesDirName, place.File), true
	case layout.KindSkill:
		return path.Join(sharedDirName, skillsDirName, place.Name, skillFileName), true
	case layout.KindSkillFile:
		return path.Join(sharedDirName, skillsDirName, place.Name, place.File), true
	case layout.KindAgent:
		return path.Join(sharedDirName, agentsDirName, place.File), true
	case layout.KindNote:
		return path.Join(projectsDirName, place.Project, notesDirName, place.File), true
	case layout.KindTopic:
		return path.Join(topicsDirName, place.File), true
	case layout.KindTopicsIndex:
		return path.Join(topicsDirName, topicsIndexName), true
	default:
		return "", false
	}
}
