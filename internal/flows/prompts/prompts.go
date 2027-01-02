package prompts

import (
	"embed"
	"log/slog"
	"path"
	"sort"
	"strings"

	"claude-memory-sync/internal/domain"
)

//go:embed *.md
var files embed.FS

func Names() []string {
	entries, err := files.ReadDir(".")
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, strings.TrimSuffix(entry.Name(), path.Ext(entry.Name())))
	}
	sort.Strings(names)
	return names
}

func Default(name string) (string, error) {
	data, err := files.ReadFile(name + ".md")
	if err != nil {
		return "", domain.Error(domain.ErrNotFound, "unknown prompt", slog.String("name", name))
	}
	return string(data), nil
}

const (
	sectionIntake    = "Intake"
	sectionDream     = "Dream"
	sectionLibrary   = "Library"
	sectionProposals = "Proposals"
	sectionLessons   = "Lessons"
	sectionHabits    = "Habits"
)

type Info struct {
	Description string
	Section     string
}

func catalog() map[string]Info {
	return map[string]Info{
		"dream-fidelity":       {Section: sectionDream, Description: "Checks the note changes planned by the dream and blocks any that would lose or invent facts."},
		"dream-plan":           {Section: sectionDream, Description: "Nightly review of the notes of one project: plans which to merge, rewrite, move or archive."},
		"dream-rules":          {Section: sectionDream, Description: "Turns lasting, general lessons from the notes of a topic into changes to skills and rules."},
		"dream-rules-fix":      {Section: sectionDream, Description: "When a rule or skill change is blocked, tries to correct it so the objection no longer applies."},
		"dream-rules-judge":    {Section: sectionDream, Description: "Reviews the planned rule and skill changes and blocks weak or unsupported ones before they are written."},
		"dream-rules-select":   {Section: sectionDream, Description: "Before rules are written from a topic, picks the existing rules and skills about the same subject."},
		"dream-skills-judge":   {Section: sectionDream, Description: "Checks each skill merge, split, generalisation or retirement for lost or invented instructions."},
		"dream-skills-review":  {Section: sectionDream, Description: "Every few days, looks across all global skills for ones to merge, split, generalise or retire."},
		"dream-skills-rewrite": {Section: sectionDream, Description: "Writes the new text of the skills that the skills review chose to merge, split or generalise."},
		"dream-topics":         {Section: sectionDream, Description: "During the dream, sorts the notes of a project by topic and adds a topic when none fits."},
		"dream-topics-curate":  {Section: sectionDream, Description: "After topic sorting, when needed, arranges the topics into a hierarchy and links related ones."},
		"habits-define":        {Section: sectionHabits, Description: "Rewrites habit definitions that misled the sorting of corrections you moved."},
		"habits-mark":          {Section: sectionHabits, Description: "Picks the messages in stored sessions where you corrected the assistant."},
		"habits-review":        {Section: sectionHabits, Description: "Looks for faults that come back in your corrections and that no habit describes well."},
		"habits-sort":          {Section: sectionHabits, Description: "Puts each correction under the habit of the assistant that it shows."},
		"intake-judge":         {Section: sectionIntake, Description: "During intake, keeps from the files machines send only what is new or updates an existing note."},
		"lessons-check":        {Section: sectionLessons, Description: "Drops the new lessons from sessions that notes, rules or skills already tell."},
		"lessons-extract":      {Section: sectionLessons, Description: "Reads new parts of stored sessions and writes down the lasting lessons nobody wrote down yet."},
		"library-chat":         {Section: sectionLibrary, Description: "Answers you when you chat in the library about how to improve a file."},
		"library-revise":       {Section: sectionLibrary, Description: "Writes the new text of a library file from the conversation you had about it."},
		"proposal-chat":        {Section: sectionProposals, Description: "Answers you while you discuss and refine a proposal before approving it."},
		"taskmine-cleanup":     {Section: sectionProposals, Description: "After an approved skill proposal is applied, deletes or trims the notes cited in the Evidence section of the skill."},
	}
}

func Describe(name string) (Info, error) {
	info, ok := catalog()[name]
	if !ok {
		return Info{}, domain.Error(domain.ErrNotFound, "unknown prompt", slog.String("name", name))
	}
	return info, nil
}

const (
	legacyGlobalDir     = "global/"
	legacyNotesIndex    = "MEMORY.md"
	legacyInstructions  = "CLAUDE.md"
	legacySkillFile     = "SKILL.md"
	legacyMetadataType  = "metadata.type"
	legacyMetadataBlock = "metadata:"
	legacyRuleGlobs     = "paths:"
	legacyNotesDir      = "/memory/"
)

func LegacyTerms(content string) []string {
	terms := []string{
		legacyGlobalDir,
		legacyNotesIndex,
		legacyInstructions,
		legacySkillFile,
		legacyMetadataType,
		legacyMetadataBlock,
		legacyRuleGlobs,
		legacyNotesDir,
	}
	found := []string{}
	for _, term := range terms {
		if strings.Contains(content, term) {
			found = append(found, term)
		}
	}
	return found
}
