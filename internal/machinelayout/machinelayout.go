package machinelayout

import (
	"path"
	"strings"
)

const (
	sharedDirName    = "global"
	plainDirName     = "roots"
	projectsDirName  = "projects"
	notesDirName     = "memory"
	notesIndexName   = "MEMORY.md"
	topicsDirName    = "topics"
	topicsIndexName  = "INDEX.md"
	instructionsName = "CLAUDE.md"
	rulesDirName     = "rules"
	skillsDirName    = "skills"
	skillFileName    = "SKILL.md"
	agentsDirName    = "agents"
	markdownSuffix   = ".md"

	topicSegments = 2
	noteSegments  = 4
)

type NotePath struct {
	Project string
	File    string
}

func SharedDir() string {
	return sharedDirName
}

func PlainDir() string {
	return plainDirName
}

func ProjectsDir() string {
	return projectsDirName
}

func ConfigAreas() []string {
	return []string{sharedDirName, plainDirName}
}

func TopicsDir() string {
	return topicsDirName
}

func TopicsIndex() string {
	return path.Join(topicsDirName, topicsIndexName)
}

func Instructions() string {
	return path.Join(sharedDirName, instructionsName)
}

func RulesDir() string {
	return path.Join(sharedDirName, rulesDirName)
}

func SkillsDir() string {
	return path.Join(sharedDirName, skillsDirName)
}

func SkillFileName() string {
	return skillFileName
}

func AgentsDir() string {
	return path.Join(sharedDirName, agentsDirName)
}

func NotesIndexName() string {
	return notesIndexName
}

func Note(project, file string) string {
	return path.Join(projectsDirName, project, notesDirName, file)
}

func NotesIndex(project string) string {
	return Note(project, notesIndexName)
}

func Within(path, dir string) bool {
	return strings.HasPrefix(path, dir+"/")
}

func IsTopicsIndex(path string) bool {
	return path == TopicsIndex()
}

func IsTopicPage(path string) bool {
	segments, ok := wellFormedSegments(path)
	if !ok || len(segments) != topicSegments || segments[0] != topicsDirName {
		return false
	}
	return segments[1] != topicsIndexName && strings.HasSuffix(segments[1], markdownSuffix)
}

func NoteFile(machinePath string) (NotePath, bool) {
	segments, ok := wellFormedSegments(machinePath)
	if !ok || len(segments) != noteSegments {
		return NotePath{}, false
	}
	if segments[0] != projectsDirName || segments[2] != notesDirName {
		return NotePath{}, false
	}
	file := segments[3]
	if file == notesIndexName || !strings.HasSuffix(file, markdownSuffix) {
		return NotePath{}, false
	}
	return NotePath{Project: segments[1], File: file}, true
}

func WellFormed(machinePath string) bool {
	_, ok := wellFormedSegments(machinePath)
	return ok
}

func wellFormedSegments(p string) ([]string, bool) {
	segments := strings.Split(p, "/")
	for _, segment := range segments {
		if segment == "" || segment == "." || segment == ".." {
			return nil, false
		}
	}
	return segments, true
}
