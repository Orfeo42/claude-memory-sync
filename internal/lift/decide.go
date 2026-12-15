package lift

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/guardrails"
)

type Decision string

const (
	DecisionApply  Decision = "apply"
	DecisionReview Decision = "review"
	DecisionReject Decision = "reject"
)

const (
	ReasonLoadsEverywhere = "rule would load in every session"
	ReasonLostPaths       = "rule lost its paths"
)

type Facts struct {
	WorkDir string
	Notes   map[string]bool
}

type Verdict struct {
	Op       Op
	Decision Decision
	Reason   string
}

var kebabPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func Decide(ops []Op, facts Facts) []Verdict {
	usedCovers := map[string]bool{}
	usedTargets := map[string]bool{}
	verdicts := make([]Verdict, 0, len(ops))
	for _, op := range ops {
		verdict := decideOne(op, facts, usedCovers, usedTargets)
		if verdict.Decision != DecisionReject {
			usedTargets[op.Target] = true
			for _, cover := range op.Covers {
				usedCovers[cover] = true
			}
		}
		verdicts = append(verdicts, verdict)
	}
	return verdicts
}

func reject(op Op, reason string) Verdict {
	return Verdict{Op: op, Decision: DecisionReject, Reason: reason}
}

func decideOne(op Op, facts Facts, usedCovers, usedTargets map[string]bool) Verdict {
	name, kind, ok := targetName(op.Target)
	if !ok || !kebabPattern.MatchString(name) || (op.Kind != KindCovered && kind != op.Kind) {
		return reject(op, "invalid target")
	}
	if reason := checkNotes(op.Sources, facts, nil, "source"); reason != "" {
		return reject(op, reason)
	}
	if reason := checkNotes(op.Covers, facts, usedCovers, "cover"); reason != "" {
		return reject(op, reason)
	}
	if usedTargets[op.Target] {
		return reject(op, "target already used")
	}

	existing, exists := readExisting(facts.WorkDir, op.Target)
	if op.Kind == KindCovered {
		return decideCovered(op, exists)
	}
	return decideContent(op, name, existing, exists)
}

func decideCovered(op Op, exists bool) Verdict {
	if !exists {
		return reject(op, "covering file missing")
	}
	return Verdict{Op: op, Decision: DecisionApply, Reason: "already covered"}
}

func decideContent(op Op, name string, existing []byte, exists bool) Verdict {
	doc, reason := checkContent(op, name)
	if reason != "" {
		return reject(op, reason)
	}
	if !exists {
		return decideNew(op, doc, projectCount(op.Sources, op.Covers))
	}
	return decideExisting(op, doc, existing)
}

func checkNotes(notes []string, facts Facts, used map[string]bool, label string) string {
	for _, note := range notes {
		if _, _, ok := splitCover(note); !ok || !facts.Notes[note] {
			return "invalid " + label
		}
		info, err := os.Lstat(filepath.Join(facts.WorkDir, filepath.FromSlash(note)))
		if err != nil || !info.Mode().IsRegular() {
			return label + " is not a file"
		}
		if used[note] {
			return label + " already used"
		}
	}
	return ""
}

func readExisting(workDir, target string) ([]byte, bool) {
	full := filepath.Join(workDir, filepath.FromSlash(target))
	info, err := os.Lstat(full)
	if err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, false
	}
	return data, true
}

func checkContent(op Op, name string) (frontmatter.Document, string) {
	if len(op.Content) == 0 {
		return frontmatter.Document{}, "empty content"
	}
	if guardrails.ScanSecrets(op.Content) != nil {
		return frontmatter.Document{}, "secret detected"
	}
	if guardrails.ScanHidden(op.Content) != nil {
		return frontmatter.Document{}, "hidden characters"
	}
	doc, err := frontmatter.Parse(op.Content)
	if err != nil {
		return doc, "invalid frontmatter"
	}
	if op.Kind == KindSkill && (!doc.Present || doc.Name != name || doc.Description == "") {
		return doc, "invalid skill frontmatter"
	}
	return doc, ""
}

func projectCount(sources, covers []string) int {
	var keys []string
	for _, note := range slices.Concat(sources, covers) {
		if key, _, ok := splitCover(note); ok && !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	return len(keys)
}

func decideNew(op Op, doc frontmatter.Document, projects int) Verdict {
	if projects < 2 {
		return reject(op, "fewer than two projects")
	}
	if op.Kind == KindRule && len(doc.AppliesTo) == 0 {
		return Verdict{Op: op, Decision: DecisionReview, Reason: ReasonLoadsEverywhere}
	}
	return Verdict{Op: op, Decision: DecisionApply, Reason: "new " + string(op.Kind)}
}

func decideExisting(op Op, doc frontmatter.Document, existing []byte) Verdict {
	if string(existing) == string(op.Content) {
		return Verdict{Op: op, Decision: DecisionApply, Reason: "unchanged"}
	}
	if op.Kind == KindRule && len(doc.AppliesTo) == 0 {
		old, err := frontmatter.Parse(existing)
		if err == nil && len(old.AppliesTo) > 0 {
			return Verdict{Op: op, Decision: DecisionReview, Reason: ReasonLostPaths}
		}
	}
	return Verdict{Op: op, Decision: DecisionApply, Reason: "changed"}
}

func CheckSkillContent(name string, content []byte) string {
	_, reason := checkContent(Op{Kind: KindSkill, Content: content}, name)
	return reason
}
