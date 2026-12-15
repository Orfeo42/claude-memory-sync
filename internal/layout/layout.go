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
	KindNotesIndex   Kind = "notes-index"
	KindTopic        Kind = "topic"
	KindTopicsIndex  Kind = "topics-index"
	KindArchivedNote Kind = "archived-note"
	KindPlain        Kind = "plain"
	KindOther        Kind = "other"
)

const (
	sharedDirName     = "global"
	instructionsName  = "CLAUDE.md"
	rulesDirName      = "rules"
	skillsDirName     = "skills"
	skillFileName     = "SKILL.md"
	agentsDirName     = "agents"
	projectsDirName   = "projects"
	notesDirName      = "memory"
	notesIndexName    = "MEMORY.md"
	topicsDirName     = "topics"
	topicsIndexName   = "INDEX.md"
	archiveDirName    = "archive"
	plainDirName      = "roots"
	listsFileName     = "sync.yaml"
	markdownExtension = ".md"
	notesGlobMiddle   = "*"
)

type Place struct {
	Kind    Kind
	Project string
	Name    string
	File    string
}

func Instructions() string {
	return path.Join(sharedDirName, instructionsName)
}

func SharedDir() string {
	return sharedDirName
}

func RulesDir() string {
	return path.Join(sharedDirName, rulesDirName)
}

func Rule(file string) string {
	return path.Join(RulesDir(), file)
}

func SkillsDir() string {
	return path.Join(sharedDirName, skillsDirName)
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

func AgentsDir() string {
	return path.Join(sharedDirName, agentsDirName)
}

func Agent(file string) string {
	return path.Join(AgentsDir(), file)
}

func ProjectsDir() string {
	return projectsDirName
}

func ProjectDir(project string) string {
	return path.Join(projectsDirName, project)
}

func NotesDir(project string) string {
	return path.Join(ProjectDir(project), notesDirName)
}

func Note(project, file string) string {
	return path.Join(NotesDir(project), file)
}

func NotesIndex(project string) string {
	return path.Join(NotesDir(project), notesIndexName)
}

func NotesIndexName() string {
	return notesIndexName
}

func SkillFileName() string {
	return skillFileName
}

func TopicsDir() string {
	return topicsDirName
}

func Topic(slug string) string {
	return path.Join(topicsDirName, slug+markdownExtension)
}

func TopicsIndex() string {
	return path.Join(topicsDirName, topicsIndexName)
}

func ArchiveDir() string {
	return archiveDirName
}

func ArchivedNote(project, file string) string {
	return path.Join(archiveDirName, projectsDirName, project, notesDirName, file)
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

func ConfigAreas() []string {
	return []string{sharedDirName, plainDirName}
}

func NotesGlob() string {
	return path.Join(projectsDirName, notesGlobMiddle, notesDirName)
}

func Classify(p string) Place {
	segments := strings.Split(p, "/")
	if !wellFormed(segments) {
		return Place{Kind: KindOther}
	}
	switch segments[0] {
	case sharedDirName:
		return classifyShared(segments)
	case projectsDirName:
		return classifyProject(segments)
	case topicsDirName:
		return classifyTopic(segments)
	case archiveDirName:
		return classifyArchive(segments)
	case plainDirName:
		return classifyPlain(segments)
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

func classifyShared(segments []string) Place {
	if len(segments) == 2 && segments[1] == instructionsName {
		return Place{Kind: KindInstructions, File: instructionsName}
	}
	if len(segments) < 3 {
		return Place{Kind: KindOther}
	}
	switch segments[1] {
	case rulesDirName:
		return classifyMarkdown(segments, KindRule)
	case agentsDirName:
		return classifyMarkdown(segments, KindAgent)
	case skillsDirName:
		return classifySkill(segments)
	}
	return Place{Kind: KindOther}
}

func classifyMarkdown(segments []string, kind Kind) Place {
	if len(segments) != 3 || !strings.HasSuffix(segments[2], markdownExtension) {
		return Place{Kind: KindOther}
	}
	return Place{Kind: kind, Name: strings.TrimSuffix(segments[2], markdownExtension), File: segments[2]}
}

func classifySkill(segments []string) Place {
	if len(segments) < 4 {
		return Place{Kind: KindOther}
	}
	if len(segments) == 4 && segments[3] == skillFileName {
		return Place{Kind: KindSkill, Name: segments[2], File: skillFileName}
	}
	return Place{Kind: KindSkillFile, Name: segments[2], File: strings.Join(segments[3:], "/")}
}

func classifyProject(segments []string) Place {
	if len(segments) < 2 {
		return Place{Kind: KindOther}
	}
	other := Place{Kind: KindOther, Project: segments[1]}
	if len(segments) != 4 || segments[2] != notesDirName {
		return other
	}
	if segments[3] == notesIndexName {
		return Place{Kind: KindNotesIndex, Project: segments[1], File: notesIndexName}
	}
	if strings.HasSuffix(segments[3], markdownExtension) {
		return Place{Kind: KindNote, Project: segments[1], Name: strings.TrimSuffix(segments[3], markdownExtension), File: segments[3]}
	}
	return other
}

func classifyTopic(segments []string) Place {
	if len(segments) != 2 {
		return Place{Kind: KindOther}
	}
	if segments[1] == topicsIndexName {
		return Place{Kind: KindTopicsIndex, File: topicsIndexName}
	}
	if strings.HasSuffix(segments[1], markdownExtension) {
		return Place{Kind: KindTopic, Name: strings.TrimSuffix(segments[1], markdownExtension), File: segments[1]}
	}
	return Place{Kind: KindOther}
}

func classifyArchive(segments []string) Place {
	if len(segments) != 5 || segments[1] != projectsDirName || segments[3] != notesDirName {
		return Place{Kind: KindOther}
	}
	return Place{
		Kind:    KindArchivedNote,
		Project: segments[2],
		Name:    strings.TrimSuffix(segments[4], markdownExtension),
		File:    segments[4],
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
