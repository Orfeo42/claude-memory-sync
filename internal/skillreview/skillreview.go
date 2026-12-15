package skillreview

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/lift"
)

type Action string

const (
	ActionMerge      Action = "merge"
	ActionSplit      Action = "split"
	ActionGeneralise Action = "generalise"
	ActionRetire     Action = "retire"
)

type Candidate struct {
	Action Action
	Skills []string
	Reason string
}

type Skill struct {
	Name       string
	Content    []byte
	ExtraFiles int
	Uses       int
	AgeDays    int
	Pending    bool
}

type Facts struct {
	Skills        map[string]Skill
	UsageCovered  bool
	MaxCandidates int
}

type Checked struct {
	Candidate Candidate
	Reason    string
}

type File struct {
	Name    string
	Content []byte
}

type Change struct {
	Write  []File
	Delete []string
}

const RetireMinAgeDays = 90

var splitNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,63}$`)

func Target(name string) string {
	return layout.Skill(name)
}

func Catalogue(skills []Skill) string {
	sorted := slices.Clone(skills)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })

	var b strings.Builder
	for _, skill := range sorted {
		description := "(no description)"
		doc, err := frontmatter.Parse(skill.Content)
		if err == nil && doc.Description != "" {
			description = strings.Join(strings.Fields(doc.Description), " ")
		}
		lines := strings.Count(string(skill.Content), "\n")
		fmt.Fprintf(&b, "%s | uses: %d | lines: %d | extra files: %d | %s\n",
			skill.Name, skill.Uses, lines, skill.ExtraFiles, description)
	}
	return b.String()
}

func Check(candidates []Candidate, facts Facts) []Checked {
	taken := map[string]bool{}
	accepted := 0
	checked := make([]Checked, 0, len(candidates))
	for _, c := range candidates {
		reason := checkOne(c, facts, taken)
		if reason == "" && facts.MaxCandidates > 0 && accepted >= facts.MaxCandidates {
			reason = "over the limit for one run"
		}
		if reason == "" {
			accepted++
			for _, name := range c.Skills {
				taken[name] = true
			}
		}
		checked = append(checked, Checked{Candidate: c, Reason: reason})
	}
	return checked
}

func checkOne(c Candidate, facts Facts, taken map[string]bool) string {
	if reason := checkNames(c, facts, taken); reason != "" {
		return reason
	}
	switch c.Action {
	case ActionMerge:
		return checkMerge(c, facts)
	case ActionRetire:
		return checkRetire(facts, facts.Skills[c.Skills[0]])
	case ActionSplit, ActionGeneralise:
	}
	return ""
}

func checkNames(c Candidate, facts Facts, taken map[string]bool) string {
	for _, name := range c.Skills {
		if _, ok := facts.Skills[name]; !ok {
			return "unknown skill " + name
		}
	}
	if c.Action == ActionMerge {
		distinct := slices.Clone(c.Skills)
		slices.Sort(distinct)
		if len(slices.Compact(distinct)) != len(c.Skills) || len(c.Skills) < 2 {
			return "merge needs two different skills"
		}
	}
	for _, name := range c.Skills {
		if taken[name] {
			return "skill already in another change: " + name
		}
	}
	for _, name := range c.Skills {
		if facts.Skills[name].Pending {
			return "proposal waiting for " + name
		}
	}
	return ""
}

func extraFilesReason(name string) string {
	return name + " has files besides " + layout.SkillFileName()
}

func checkMerge(c Candidate, facts Facts) string {
	for _, name := range c.Skills[1:] {
		if facts.Skills[name].ExtraFiles > 0 {
			return extraFilesReason(name)
		}
	}
	return ""
}

func checkRetire(facts Facts, skill Skill) string {
	if skill.ExtraFiles > 0 {
		return extraFilesReason(skill.Name)
	}
	if !facts.UsageCovered {
		return "usage data does not cover the window"
	}
	if skill.Uses > 0 {
		return skill.Name + " was used"
	}
	if skill.AgeDays < RetireMinAgeDays {
		return skill.Name + " is too new"
	}
	return ""
}

func Resolve(c Candidate, files []File, facts Facts) (Change, string) {
	switch c.Action {
	case ActionRetire:
		if len(files) != 0 {
			return Change{}, "retire must not return files"
		}
		return Change{Delete: []string{c.Skills[0]}}, ""
	case ActionMerge:
		return resolveMerge(c, files)
	case ActionGeneralise:
		return resolveGeneralise(c, files, facts)
	case ActionSplit:
		return resolveSplit(c, files, facts)
	}
	return Change{}, "unknown action"
}

func resolveMerge(c Candidate, files []File) (Change, string) {
	if len(files) != 1 || files[0].Name != c.Skills[0] {
		return Change{}, "merge must return exactly the kept skill"
	}
	if reason := checkFiles(files); reason != "" {
		return Change{}, reason
	}
	return Change{Write: files, Delete: slices.Clone(c.Skills[1:])}, ""
}

func resolveGeneralise(c Candidate, files []File, facts Facts) (Change, string) {
	if len(files) != 1 {
		return Change{}, "generalise must return exactly the skill"
	}
	old := c.Skills[0]
	if files[0].Name != old {
		return resolveRename(old, files[0], facts)
	}
	if string(files[0].Content) == string(facts.Skills[old].Content) {
		return Change{}, "no change"
	}
	if reason := checkFiles(files); reason != "" {
		return Change{}, reason
	}
	return Change{Write: files}, ""
}

func resolveRename(old string, file File, facts Facts) (Change, string) {
	if !splitNamePattern.MatchString(file.Name) {
		return Change{}, file.Name + " is not a valid skill name"
	}
	if _, exists := facts.Skills[file.Name]; exists {
		return Change{}, file.Name + " already exists"
	}
	if facts.Skills[old].ExtraFiles > 0 {
		return Change{}, extraFilesReason(old)
	}
	if reason := checkFiles([]File{file}); reason != "" {
		return Change{}, reason
	}
	return Change{Write: []File{file}, Delete: []string{old}}, ""
}

func resolveSplit(c Candidate, files []File, facts Facts) (Change, string) {
	if len(files) < 2 {
		return Change{}, "split must return at least two skills"
	}
	var original File
	var others []File
	for _, file := range files {
		if file.Name == c.Skills[0] {
			if original.Name != "" {
				return Change{}, "split must return exactly one file for " + c.Skills[0]
			}
			original = file
			continue
		}
		others = append(others, file)
	}
	if original.Name == "" {
		return Change{}, "split must return exactly one file for " + c.Skills[0]
	}
	for _, file := range others {
		if _, exists := facts.Skills[file.Name]; exists {
			return Change{}, file.Name + " already exists"
		}
		if !splitNamePattern.MatchString(file.Name) {
			return Change{}, file.Name + " is not a valid skill name"
		}
	}
	sort.Slice(others, func(i, j int) bool { return others[i].Name < others[j].Name })
	ordered := append([]File{original}, others...)
	if reason := checkFiles(ordered); reason != "" {
		return Change{}, reason
	}
	return Change{Write: ordered}, ""
}

func checkFiles(files []File) string {
	for _, file := range files {
		if reason := lift.CheckSkillContent(file.Name, file.Content); reason != "" {
			return file.Name + ": " + reason
		}
	}
	return ""
}

func quoteAll(names []string) string {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = "`" + name + "`"
	}
	return strings.Join(quoted, ", ")
}

func Reason(c Candidate) string {
	switch c.Action {
	case ActionMerge:
		return "Merge " + quoteAll(c.Skills[1:]) + " into `" + c.Skills[0] + "`: " + c.Reason
	case ActionSplit:
		return "Split `" + c.Skills[0] + "`: " + c.Reason
	case ActionGeneralise:
		return "Generalise `" + c.Skills[0] + "`: " + c.Reason
	case ActionRetire:
		return "Retire `" + c.Skills[0] + "`: " + c.Reason
	}
	return c.Reason
}

func Notes(c Candidate, change Change) map[string]string {
	kept := c.Skills[0]
	notes := map[string]string{}
	switch c.Action {
	case ActionMerge:
		notes[kept] = "now also covers " + quoteAll(c.Skills[1:])
		for _, name := range change.Delete {
			notes[name] = "merged into `" + kept + "`"
		}
	case ActionSplit:
		var created []string
		for _, file := range change.Write {
			if file.Name != kept {
				created = append(created, file.Name)
				notes[file.Name] = "split out of `" + kept + "`"
			}
		}
		notes[kept] = "narrowed; the rest moves to " + quoteAll(created)
	case ActionGeneralise:
		if len(change.Write) == 1 && change.Write[0].Name != kept {
			notes[change.Write[0].Name] = "generalised from `" + kept + "`"
			notes[kept] = "renamed to `" + change.Write[0].Name + "`"
			break
		}
		notes[kept] = "generalised"
	case ActionRetire:
		notes[kept] = "retired: no use in " + strconv.Itoa(RetireMinAgeDays) + " days"
	}
	return notes
}
