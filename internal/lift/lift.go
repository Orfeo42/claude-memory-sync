package lift

import (
	"path"
	"strings"
)

type Kind string

const (
	KindSkill   Kind = "skill"
	KindRule    Kind = "rule"
	KindCovered Kind = "covered"
)

type Op struct {
	Kind    Kind
	Target  string
	Content []byte
	Sources []string
	Covers  []string
}

const (
	skillsPrefix = "global/skills/"
	rulesPrefix  = "global/rules/"
	skillFile    = "SKILL.md"
	memoryIndex  = "MEMORY.md"
)

func splitCover(cover string) (string, string, bool) {
	parts := strings.Split(cover, "/")
	if len(parts) != 4 || parts[0] != "projects" || parts[2] != "memory" {
		return "", "", false
	}
	key, file := parts[1], parts[3]
	if key == "" || key == "." || key == ".." || !strings.HasSuffix(file, ".md") || file == memoryIndex {
		return "", "", false
	}
	return key, file, true
}

func targetName(target string) (string, Kind, bool) {
	if path.Clean(target) != target {
		return "", "", false
	}
	if rest, ok := strings.CutPrefix(target, rulesPrefix); ok {
		name, hasSuffix := strings.CutSuffix(rest, ".md")
		return name, KindRule, hasSuffix && !strings.Contains(name, "/")
	}
	rest, ok := strings.CutPrefix(target, skillsPrefix)
	if !ok {
		return "", "", false
	}
	name, file := path.Split(rest)
	return strings.TrimSuffix(name, "/"), KindSkill, file == skillFile && name != ""
}
