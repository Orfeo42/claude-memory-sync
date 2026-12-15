package lift

import (
	"path"
	"strings"

	"claude-memory-sync/internal/layout"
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

func splitCover(cover string) (string, string, bool) {
	place := layout.Classify(cover)
	if place.Kind != layout.KindNote {
		return "", "", false
	}
	return place.Project, place.File, true
}

func targetName(target string) (string, Kind, bool) {
	if path.Clean(target) != target {
		return "", "", false
	}
	if rest, ok := strings.CutPrefix(target, layout.RulesDir()+"/"); ok {
		name, hasSuffix := strings.CutSuffix(rest, ".md")
		return name, KindRule, hasSuffix && !strings.Contains(name, "/")
	}
	rest, ok := strings.CutPrefix(target, layout.SkillsDir()+"/")
	if !ok {
		return "", "", false
	}
	name, file := path.Split(rest)
	return strings.TrimSuffix(name, "/"), KindSkill, file == layout.SkillFileName() && name != ""
}
