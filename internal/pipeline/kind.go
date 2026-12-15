package pipeline

import (
	"maps"
	pathpkg "path"
	"slices"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
)

type Kind string

const (
	KindSkill        Kind = "skill"
	KindRule         Kind = "rule"
	KindAgent        Kind = "agent"
	KindGlobal       Kind = "global"
	KindProjectEntry Kind = "project-entry"
	KindBug          Kind = "bug"
	KindOneTimeTask  Kind = "one-time-task"
	KindCodeChange   Kind = "code-change"
)

const (
	bugPrefix  = "bug-"
	taskPrefix = "task-"
	todoPrefix = "todo-"
)

func ParseKind(s string) (Kind, error) {
	switch kind := Kind(s); kind {
	case KindSkill, KindRule, KindAgent, KindGlobal, KindProjectEntry, KindBug, KindOneTimeTask, KindCodeChange:
		return kind, nil
	default:
		return "", domain.Error(domain.ErrValidation, "unknown proposal kind")
	}
}

func KindOf(target string) Kind {
	switch {
	case layout.Within(target, layout.SkillsDir()):
		return KindSkill
	case layout.Within(target, layout.RulesDir()):
		return KindRule
	case layout.Within(target, layout.AgentsDir()):
		return KindAgent
	case layout.Classify(target).Kind == layout.KindInstructions:
		return KindGlobal
	}

	name := pathpkg.Base(target)
	switch {
	case strings.HasPrefix(name, bugPrefix):
		return KindBug
	case strings.HasPrefix(name, taskPrefix):
		return KindOneTimeTask
	case strings.HasPrefix(name, todoPrefix):
		return KindCodeChange
	default:
		return KindProjectEntry
	}
}

func GroupOf(target string) string {
	if name, ok := layout.SkillName(target); ok {
		return name
	}
	return pathpkg.Base(target)
}

func PathspecsOf(files []File) []string {
	unique := map[string]struct{}{}
	for _, f := range files {
		unique[pathspecOfTarget(f.TargetPath)] = struct{}{}
	}
	return slices.Sorted(maps.Keys(unique))
}

func pathspecOfTarget(target string) string {
	if project, ok := layout.Project(target); ok {
		return layout.ProjectDir(project)
	}
	if name, ok := layout.SkillName(target); ok {
		return layout.SkillDir(name)
	}
	switch {
	case layout.Within(target, layout.RulesDir()):
		return layout.RulesDir()
	case layout.Within(target, layout.AgentsDir()):
		return layout.AgentsDir()
	}
	return target
}
