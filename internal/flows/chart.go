package flows

import (
	"slices"
	"strconv"

	"claude-memory-sync/internal/corrections"
)

const (
	chartApplyID      = "apply"
	chartCollectID    = "collect"
	chartCollectTitle = "Collect"
	chartSaveID       = "save"
)

const (
	stepSyncRules          = "sync_rules"
	stepEnsureWork         = "ensure_work"
	stepRefreshTopics      = "refresh_topics"
	stepScan               = "scan"
	stepDropArchived       = "drop_archived"
	stepConfigMerge        = "config_merge"
	stepSyncLists          = "sync_lists"
	stepProjectKeys        = "project_keys"
	stepJudgePrefix        = "judge:"
	stepLinks              = "links"
	stepPush               = "push"
	stepAdvanceMarkers     = "advance_markers"
	stepHeld               = "held"
	stepReplay             = "replay"
	stepDreamPrefix        = "dream:"
	stepTopicsPrefix       = "topics:"
	stepRulesPrefix        = "rules:"
	stepSkillsPrefix       = "skills:"
	stepAdvanceMarker      = "advance_marker"
	stepAdvanceRulesMarker = "advance_rules_marker"
	stepExpire             = "expire"
	stepApply              = "apply"
	stepCleanup            = "cleanup"
	stepReport             = "report"
	stepNotify             = "notify"
	stepPickSessions       = "pick_sessions"
	stepLessonsPrefix      = "lessons:"
	stepHabitsPrefix       = "habits:"
	stepCollect            = "collect"
	stepFindPrefix         = "find:"
	stepCompare            = "compare"
	stepDefine             = "define"
	stepSave               = chartSaveID
)

type ChartStep struct {
	ID          string
	Title       string
	Description string
	When        string
	Prompt      string
	BackTo      string
	Runs        []string
}

type ChartStage struct {
	ID    string
	Title string
	Note  string
	Steps []ChartStep
}

func Chart(flow Name) []ChartStage {
	switch flow {
	case Intake:
		return intakeChart()
	case Lessons:
		return lessonsChart()
	case Habits:
		return habitsChart()
	case HabitsReview:
		return habitsReviewChart()
	case Dream:
		return slices.Concat(dreamNotesChart(), dreamKnowledgeChart())
	case ProposalApply:
		return proposalApplyChart()
	}
	return []ChartStage{}
}

func technicalSteps() []string {
	return []string{stepSyncRules, stepEnsureWork, stepProjectKeys, stepHeld, dreamRulesScanStep, dreamRulesRetryStep, stepReport, stepNotify}
}

func PromptFlow(prompt string) (Name, bool) {
	for _, flow := range Names() {
		for _, stage := range Chart(flow) {
			for _, step := range stage.Steps {
				if prompt != "" && step.Prompt == prompt {
					return flow, true
				}
			}
		}
	}
	return "", false
}

func intakeChart() []ChartStage {
	return []ChartStage{
		{ID: chartCollectID, Title: chartCollectTitle, Steps: []ChartStep{
			{ID: "scan", Title: "Read new files", Description: "Reads the files your machines sent since the last run.", Runs: []string{stepScan}},
			{ID: "drop_archived", Title: "Skip known notes", Description: "Ignores notes that were already archived or did not change; a newer date is still saved.", Runs: []string{stepDropArchived}},
			{ID: "config_merge", Title: "Merge settings files", Description: "Takes over changed instructions, rules, skills and agents, keeping the newest version of each file.", Runs: []string{stepConfigMerge}},
			{ID: "sync_lists", Title: "Apply sync lists", Description: "Removes or brings back files when the lists of paths to sync have changed.", Runs: []string{stepSyncLists}},
		}},
		{ID: "judge", Title: "Judge", Note: "For each project with new files", Steps: []ChartStep{
			{ID: "judge", Title: "Keep what's new", Description: "Keeps only what is new or updates an existing note.", Prompt: intakeJudgePrompt, Runs: []string{stepJudgePrefix}},
		}},
		{ID: "publish", Title: "Publish", Steps: []ChartStep{
			{ID: "links", Title: "Update links", Description: "Points links to notes that were renamed, merged, archived or already known at the file that holds the content now.", Runs: []string{stepLinks}},
			{ID: "push", Title: "Publish changes", Description: "Saves the new version of the knowledge base so your machines can receive it.", Runs: []string{stepPush}},
			{ID: "advance_markers", Title: "Mark as read", Description: "Marks the files as read so they are not read twice, while files that could not be imported are tried again.", Runs: []string{stepAdvanceMarkers}},
		}},
	}
}

func lessonsChart() []ChartStage {
	return []ChartStage{
		{ID: chartCollectID, Title: chartCollectTitle, Steps: []ChartStep{
			{ID: "pick_sessions", Title: "Pick sessions", Description: "Picks the parts of stored sessions not read yet, keeps your messages and the sentences that look like a reason or a decision, and limits the calls per run.", Runs: []string{stepPickSessions}},
		}},
		{ID: "learn", Title: "Learn", Note: "For each project with new sessions", Steps: []ChartStep{
			{ID: "extract", Title: "Find lessons", Description: "Writes down lasting lessons from the sessions, and drops every one whose quote is not found in them.", Prompt: lessonsExtractPrompt, Runs: []string{stepLessonsPrefix}},
			{ID: "check", Title: "Check known lessons", Description: "Drops the lessons that notes, rules or skills already tell.", When: "Only when lessons were found", Prompt: lessonsCheckPrompt, Runs: []string{stepLessonsPrefix}},
			{ID: chartSaveID, Title: "Save lessons", Description: "Saves each new lesson as a new note, remembers how far the sessions were read and publishes the notes.", Runs: []string{stepLessonsPrefix}},
		}},
	}
}

func habitsChart() []ChartStage {
	return []ChartStage{
		{ID: chartCollectID, Title: chartCollectTitle, Steps: []ChartStep{
			{ID: "pick_sessions", Title: "Pick sessions", Description: "Picks the parts of stored sessions not read yet and limits the batches per run.", Runs: []string{stepPickSessions}},
		}},
		{ID: "count", Title: "Count", Note: "For each batch of new messages", Steps: []ChartStep{
			{ID: "mark", Title: "Find corrections", Description: "Picks the messages in which you corrected the assistant.", Prompt: habitsMarkPrompt, Runs: []string{stepHabitsPrefix}},
			{ID: "sort", Title: "Sort into habits", Description: "Puts each correction under the habit that it shows.", When: "Only when corrections were found", Prompt: habitsSortPrompt, Runs: []string{stepHabitsPrefix}},
			{ID: chartSaveID, Title: "Save", Description: "Saves the corrections and the daily numbers, and remembers how far the sessions were read.", Runs: []string{stepHabitsPrefix}},
		}},
	}
}

func habitsReviewChart() []ChartStage {
	enough := "Only with " + strconv.Itoa(corrections.MinPatternCases) + " or more corrections from " + strconv.Itoa(corrections.MinPatternSessions) + " or more sessions"
	return []ChartStage{
		{ID: chartCollectID, Title: chartCollectTitle, Steps: []ChartStep{
			{ID: "read", Title: "Read corrections", Description: "Reads the corrections stored or changed since the last review.", Runs: []string{stepCollect}},
		}},
		{ID: "improve", Title: "Improve definitions", Note: enough, Steps: []ChartStep{
			{ID: "define", Title: "Improve definitions", Description: "Suggests clearer definitions for the habits that led to corrections you moved.", When: "Only when you moved corrections and a habit has no definition waiting", Prompt: habitsDefinePrompt, Runs: []string{stepDefine}},
		}},
		{ID: "find", Title: "Find habits", Note: enough, Steps: []ChartStep{
			{ID: "find", Title: "Look for missing habits", Description: "Asks " + strconv.Itoa(habitsReviewRuns) + " times for faults that no habit describes well.", Prompt: habitsReviewPrompt, Runs: []string{stepFindPrefix}},
			{ID: "compare", Title: "Keep what is found twice", Description: "Keeps only the faults that at least " + strconv.Itoa(corrections.MinPatternRuns) + " answers share.", Runs: []string{stepCompare}},
		}},
		{ID: chartSaveID, Title: "Save", Steps: []ChartStep{
			{ID: chartSaveID, Title: "Save suggestions", Description: "Saves the suggestions for you to decide, and remembers how far the corrections were read.", Runs: []string{stepSave}},
		}},
	}
}

func dreamNotesChart() []ChartStage {
	return []ChartStage{
		{ID: "prepare", Title: "Prepare", Steps: []ChartStep{
			{ID: "refresh_topics", Title: "Refresh topic pages", Description: "Brings the topic pages up to date first, so older page updates do not end up in later changes.", Runs: []string{stepRefreshTopics}},
			{ID: "replay", Title: "Pick projects", Description: "Picks projects with changed or unused notes, related projects and those sharing note names, or every project on the first run.", Runs: []string{stepReplay}},
		}},
		{ID: "notes", Title: "Notes", Note: "For each project to look at", Steps: []ChartStep{
			{ID: "plan", Title: "Plan changes", Description: "Plans which notes to merge, rewrite, move or archive.", When: "Not if picked only for unused notes", Prompt: dreamPlanPrompt, Runs: []string{stepDreamPrefix}},
			{ID: "fidelity", Title: "Check lost facts", Description: "Blocks any planned change that would lose or invent facts, without checking moves or the archiving of unused notes.", When: "Only when there are changes to check", Prompt: dreamFidelityPrompt, Runs: []string{stepDreamPrefix}},
			{ID: chartApplyID, Title: "Apply changes", Description: "Writes the changes that passed and archives unused notes, but skips a project that would archive too much after the first run.", Runs: []string{stepDreamPrefix}},
		}},
		{ID: "topics", Title: "Topics", Note: "For each project picked or with unsorted notes", Steps: []ChartStep{
			{ID: "sort", Title: "Sort by topic", Description: "Puts the notes of a project under topics, adding a topic when none fits.", Prompt: dreamTopicsPrompt, Runs: []string{stepTopicsPrefix}},
		}},
		{ID: "arrange", Title: "Topic tree", Note: "Once, over all topics", Steps: []ChartStep{
			{ID: "curate", Title: "Arrange topics", Description: "Arranges all topics into a hierarchy and links related ones.", When: "Only when topics changed or too many are top level", Prompt: dreamTopicsCuratePrompt, Runs: []string{dreamTopicsCurateStep}},
		}},
	}
}

func dreamKnowledgeChart() []ChartStage {
	return []ChartStage{
		{ID: "rules", Title: "Rules", Note: "For each topic with new notes or to try again", Steps: []ChartStep{
			{ID: "select", Title: "Find related rules", Description: "Picks the existing rules and skills about the same subject.", When: "Only when rules or skills exist", Prompt: dreamRulesSelectPrompt, Runs: []string{stepRulesPrefix}},
			{ID: "write", Title: "Write changes", Description: "Turns lasting lessons from the notes into changes to rules and skills.", Prompt: dreamRulesPrompt, Runs: []string{stepRulesPrefix}},
			{ID: "review", Title: "Review changes", Description: "Blocks weak or unsupported changes before they are written.", Prompt: dreamRulesJudgePrompt, Runs: []string{stepRulesPrefix}},
			{ID: "fix", Title: "Fix changes", Description: "Tries once to correct a blocked change and reviews it again, and drops it if it is still blocked.", When: "Only when blocked", Prompt: dreamRulesFixPrompt, BackTo: "review", Runs: []string{stepRulesPrefix}},
			{ID: "settle", Title: "Apply or propose", Description: "Writes the changes that passed, but asks for your approval when a new rule, or one limited to some files until now, would load in every session.", Runs: []string{stepRulesPrefix}},
		}},
		{ID: "skills", Title: "Skills", Note: "Once, every few days (setting \"" + SkillReviewDaysTitle + "\")", Steps: []ChartStep{
			{ID: "choose", Title: "Choose skills", Description: "Looks across all skills for ones to merge, split, generalise or retire.", When: "Only with " + strconv.Itoa(dreamSkillsMinSkills) + " or more skills", Prompt: dreamSkillsReviewPrompt, Runs: []string{dreamSkillsReviewStep}},
		}},
		{ID: "skill_changes", Title: "Skill changes", Note: "For each chosen skill change", Steps: []ChartStep{
			{ID: "rewrite", Title: "Rewrite skills", Description: "Writes the new text of the chosen skills.", When: "Not for a retirement", Prompt: dreamSkillsRewritePrompt, Runs: []string{stepSkillsPrefix}},
			{ID: "check_skills", Title: "Check skills", Description: "Blocks a change that would lose or invent instructions.", Prompt: dreamSkillsJudgePrompt, Runs: []string{stepSkillsPrefix}},
			{ID: "propose", Title: "Ask for approval", Description: "Sends a change that passed to you as a proposal to approve.", Runs: []string{stepSkillsPrefix}},
		}},
		{ID: "publish", Title: "Publish", Steps: []ChartStep{
			{ID: "rebuild", Title: "Rebuild topic pages", Description: "Brings the topic pages and their index up to date.", Runs: []string{dreamTopicsRebuildStep}},
			{ID: "push", Title: "Publish changes", Description: "Saves the new version of the knowledge base so your machines can receive it.", Runs: []string{stepPush}},
			{ID: "advance_markers", Title: "Remember progress", Description: "Remembers how far it got, so finished work is not repeated and failed work is tried again.", Runs: []string{stepAdvanceMarker, stepAdvanceRulesMarker}},
		}},
	}
}

func proposalApplyChart() []ChartStage {
	return []ChartStage{
		{ID: "prepare", Title: "Prepare", Steps: []ChartStep{
			{ID: "expire", Title: "Expire old proposals", Description: "Closes proposals that nobody decided on within " + strconv.Itoa(int(applyExpireAfter.Hours())/dreamSkillsHoursPerDay) + " days.", Runs: []string{stepExpire}},
		}},
		{ID: chartApplyID, Title: "Apply", Steps: []ChartStep{
			{ID: chartApplyID, Title: "Write approved proposals", Description: "Writes each approved proposal into the knowledge base.", Runs: []string{stepApply}},
		}},
		{ID: "cleanup", Title: "Clean up", Note: "For each project cited by a newly applied skill", Steps: []ChartStep{
			{ID: "cleanup", Title: "Trim old notes", Description: "Deletes or trims the notes that the new skill cites as evidence.", When: "Only when the skill cites notes", Prompt: applyCleanupPrompt, Runs: []string{stepCleanup}},
		}},
	}
}
