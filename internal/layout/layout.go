package layout

import (
	"path"
	"strings"
)

type Kind string

const (
	KindInstructions Kind = "instructions"
	KindRule         Kind = "rule"
	KindSkill        Kind = "skill"
	KindSkillFile    Kind = "skill-file"
	KindAgent        Kind = "agent"
	KindNote         Kind = "note"
	KindTopic        Kind = "topic"
	KindTopicsIndex  Kind = "topics-index"
	KindArchivedNote Kind = "archived-note"
	KindPlain        Kind = "plain"
	KindOther        Kind = "other"
)

const (
	knowledgeDirName    = "knowledge"
	instructionsDirName = "instructions"
	instructionsName    = "main.md"
	rulesDirName        = "rules"
	skillsDirName       = "skills"
	skillFileName       = "skill.md"
	agentsDirName       = "agents"
	projectsDirName     = "projects"
	notesDirName        = "notes"
	topicsDirName       = "topics"
	topicsIndexName     = "INDEX.md"
	archiveDirName      = "archive"
	plainDirName        = "plain"
	listsFileName       = "sync.yaml"
	markdownExtension   = ".md"
	notesGlobMiddle     = "*"

	minKnowledgeSegments = 3
	instructionsSegments = 3
	markdownSegments     = 3
	skillMinSegments     = 4
	projectMinSegments   = 3
	projectNoteSegments  = 5
	archiveSegments      = 6
)

type Place struct {
	Kind    Kind
	Project string
	Name    string
	File    string
}

func KnowledgeDir() string {
	return knowledgeDirName
}

func InstructionsDir() string {
	return path.Join(knowledgeDirName, instructionsDirName)
}

func Instructions() string {
	return path.Join(InstructionsDir(), instructionsName)
}

func RulesDir() string {
	return path.Join(knowledgeDirName, rulesDirName)
}

func Rule(file string) string {
	return path.Join(RulesDir(), file)
}

func SkillsDir() string {
	return path.Join(knowledgeDirName, skillsDirName)
}

func SkillDir(name string) string {
	return path.Join(SkillsDir(), name)
}

func Skill(name string) string {
	return path.Join(SkillDir(name), skillFileName)
}

func SkillFile(name, rel string) string {
	return path.Join(SkillDir(name), rel)
}

func SkillFileName() string {
	return skillFileName
}

func AgentsDir() string {
	return path.Join(knowledgeDirName, agentsDirName)
}

func Agent(file string) string {
	return path.Join(AgentsDir(), file)
}

func ProjectsDir() string {
	return path.Join(knowledgeDirName, projectsDirName)
}

func ProjectDir(project string) string {
	return path.Join(ProjectsDir(), project)
}

func NotesDir(project string) string {
	return path.Join(ProjectDir(project), notesDirName)
}

func Note(project, file string) string {
	return path.Join(NotesDir(project), file)
}

func NotesGlob() string {
	return path.Join(ProjectsDir(), notesGlobMiddle, notesDirName)
}

func TopicsDir() string {
	return path.Join(knowledgeDirName, topicsDirName)
}

func Topic(slug string) string {
	return path.Join(TopicsDir(), slug+markdownExtension)
}

func TopicsIndex() string {
	return path.Join(TopicsDir(), topicsIndexName)
}

func ArchiveDir() string {
	return path.Join(knowledgeDirName, archiveDirName)
}

func ArchivedNote(project, file string) string {
	return path.Join(ArchiveDir(), projectsDirName, project, notesDirName, file)
}

func PlainDir() string {
	return plainDirName
}

func PlainFile(root, rel string) string {
	return path.Join(plainDirName, root, rel)
}

func ListsFile() string {
	return listsFileName
}

func SharedAreas() []string {
	return []string{InstructionsDir(), RulesDir(), SkillsDir(), AgentsDir()}
}

func ConfigAreas() []string {
	return append(SharedAreas(), PlainDir())
}

func Classify(p string) Place {
	segments := strings.Split(p, "/")
	if !wellFormed(segments) {
		return Place{Kind: KindOther}
	}
	switch segments[0] {
	case knowledgeDirName:
		return classifyKnowledge(segments)
	case plainDirName:
		return classifyPlain(segments)
	}
	return Place{Kind: KindOther}
}

func classifyKnowledge(segments []string) Place {
	if len(segments) < minKnowledgeSegments {
		return Place{Kind: KindOther}
	}
	switch segments[1] {
	case instructionsDirName:
		return classifyInstructions(segments)
	case rulesDirName:
		return classifyMarkdown(segments, KindRule)
	case agentsDirName:
		return classifyMarkdown(segments, KindAgent)
	case skillsDirName:
		return classifySkill(segments)
	case projectsDirName:
		return classifyProject(segments)
	case topicsDirName:
		return classifyTopic(segments)
	case archiveDirName:
		return classifyArchive(segments)
	}
	return Place{Kind: KindOther}
}

func wellFormed(segments []string) bool {
	for _, segment := range segments {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

func classifyPlain(segments []string) Place {
	if len(segments) < 3 {
		return Place{Kind: KindOther}
	}
	return Place{Kind: KindPlain, Name: segments[1], File: strings.Join(segments[2:], "/")}
}

func classifyInstructions(segments []string) Place {
	if len(segments) == instructionsSegments && segments[2] == instructionsName {
		return Place{Kind: KindInstructions, File: instructionsName}
	}
	return Place{Kind: KindOther}
}

func classifyMarkdown(segments []string, kind Kind) Place {
	if len(segments) != markdownSegments || !strings.HasSuffix(segments[2], markdownExtension) {
		return Place{Kind: KindOther}
	}
	return Place{Kind: kind, Name: strings.TrimSuffix(segments[2], markdownExtension), File: segments[2]}
}

func classifySkill(segments []string) Place {
	if len(segments) < skillMinSegments {
		return Place{Kind: KindOther}
	}
	if len(segments) == skillMinSegments && segments[3] == skillFileName {
		return Place{Kind: KindSkill, Name: segments[2], File: skillFileName}
	}
	return Place{Kind: KindSkillFile, Name: segments[2], File: strings.Join(segments[3:], "/")}
}

func classifyProject(segments []string) Place {
	if len(segments) < projectMinSegments {
		return Place{Kind: KindOther}
	}
	other := Place{Kind: KindOther, Project: segments[2]}
	if len(segments) != projectNoteSegments || segments[3] != notesDirName {
		return other
	}
	if strings.HasSuffix(segments[4], markdownExtension) {
		return Place{Kind: KindNote, Project: segments[2], Name: strings.TrimSuffix(segments[4], markdownExtension), File: segments[4]}
	}
	return other
}

func classifyTopic(segments []string) Place {
	if len(segments) != markdownSegments {
		return Place{Kind: KindOther}
	}
	if segments[2] == topicsIndexName {
		return Place{Kind: KindTopicsIndex, File: topicsIndexName}
	}
	if strings.HasSuffix(segments[2], markdownExtension) {
		return Place{Kind: KindTopic, Name: strings.TrimSuffix(segments[2], markdownExtension), File: segments[2]}
	}
	return Place{Kind: KindOther}
}

func classifyArchive(segments []string) Place {
	if len(segments) != archiveSegments || segments[2] != projectsDirName || segments[4] != notesDirName {
		return Place{Kind: KindOther}
	}
	return Place{
		Kind:    KindArchivedNote,
		Project: segments[3],
		Name:    strings.TrimSuffix(segments[5], markdownExtension),
		File:    segments[5],
	}
}

func SkillName(p string) (string, bool) {
	place := Classify(p)
	if place.Kind != KindSkill && place.Kind != KindSkillFile {
		return "", false
	}
	return place.Name, true
}

func Project(p string) (string, bool) {
	place := Classify(p)
	if place.Project == "" || place.Kind == KindArchivedNote {
		return "", false
	}
	return place.Project, true
}

func Within(path, dir string) bool {
	return strings.HasPrefix(path, dir+"/")
}

func ConfigArea(path string) (string, bool) {
	for _, area := range ConfigAreas() {
		if Within(path, area) {
			return area, true
		}
	}
	return "", false
}
