package lift

import "claude-memory-sync/internal/layout"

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
	place := layout.Classify(target)
	if place.Kind == layout.KindRule {
		return place.Name, KindRule, true
	}
	if place.Kind == layout.KindSkill {
		return place.Name, KindSkill, true
	}
	return "", "", false
}
