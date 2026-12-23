package flows

import (
	"slices"
	"strconv"
)

const chartApplyID = "apply"

const (
	stepSyncRules          = "sync_rules"
	stepEnsureWork         = "ensure_work"
	stepScan               = "scan"
	stepDropArchived       = "drop_archived"
	stepConfigMerge        = "config_merge"
	stepSyncLists          = "sync_lists"
	stepProjectKeys        = "project_keys"
	stepJudgePrefix        = "judge:"
	stepPush               = "push"
	stepAdvanceMarkers     = "advance_markers"
	stepHeld               = "held"
	stepReplay             = "replay"
	stepDreamPrefix        = "dream:"
	stepTopicsPrefix       = "topics:"
	stepFacts              = "facts"
	stepFactsPrefix        = "facts:"
	stepRulesPrefix        = "rules:"
	stepSkillsPrefix       = "skills:"
	stepAdvanceMarker      = "advance_marker"
	stepAdvanceFactsMarker = "advance_facts_marker"
	stepAdvanceRulesMarker = "advance_rules_marker"
	stepExpire             = "expire"
	stepApply              = "apply"
	stepCleanup            = "cleanup"
	stepReport             = "report"
	stepNotify             = "notify"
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
	Param string
	Steps []ChartStep
}

func Chart(flow Name) []ChartStage {
	switch flow {
	case Intake:
		return intakeChart()
	case Dream:
		return slices.Concat(dreamNotesChart(), dreamKnowledgeChart())
	case ProposalApply:
		return proposalApplyChart()
	}
	return []ChartStage{}
}

func technicalSteps() []string {
	return []string{stepSyncRules, stepEnsureWork, stepProjectKeys, stepHeld, stepFacts, dreamFactsScanStep, dreamRulesScanStep, dreamRulesRetryStep, stepReport, stepNotify}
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
		{ID: "collect", Title: "Collect", Steps: []ChartStep{
			{ID: "scan", Title: "Read new files", Description: "Reads the files your machines sent since the last run.", Runs: []string{stepScan}},
			{ID: "drop_archived", Title: "Skip archived notes", Description: "Ignores notes that were already archived.", Runs: []string{stepDropArchived}},
			{ID: "config_merge", Title: "Merge settings files", Description: "Takes over changed instructions, rules, skills and agents, keeping the newest version of each file.", Runs: []string{stepConfigMerge}},
			{ID: "sync_lists", Title: "Apply sync lists", Description: "Removes or brings back files when the lists of paths to sync have changed.", Runs: []string{stepSyncLists}},
		}},
		{ID: "judge", Title: "Judge", Note: "For each project with new files", Steps: []ChartStep{
			{ID: "judge", Title: "Keep what's new", Description: "Keeps only what is new or updates an existing note.", Prompt: intakeJudgePrompt, Runs: []string{stepJudgePrefix}},
		}},
		{ID: "publish", Title: "Publish", Steps: []ChartStep{
			{ID: "push", Title: "Publish changes", Description: "Saves the new version of the knowledge base so your machines can receive it.", Runs: []string{stepPush}},
			{ID: "advance_markers", Title: "Mark as read", Description: "Marks the files as read so they are not read twice, while files that could not be imported are tried again.", Runs: []string{stepAdvanceMarkers}},
		}},
	}
}

func dreamNotesChart() []ChartStage {
	return []ChartStage{
		{ID: "prepare", Title: "Prepare", Steps: []ChartStep{
			{ID: "unlink_archived", Title: "Remove old links", Description: "Removes links that point to archived notes.", Runs: []string{dreamUnlinkStep}},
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
		{ID: "facts", Title: "Facts", Note: "For each topic with new notes", Param: ParamKnowledgePages, Steps: []ChartStep{
			{ID: "extract", Title: "Extract facts", Description: "Turns the new or changed notes of a topic into short facts that name their source notes.", Prompt: dreamFactsPrompt, Runs: []string{stepFactsPrefix}},
			{ID: "check_facts", Title: "Check facts", Description: "Keeps only the new or replaced facts that their source notes support.", When: "Only when facts are new or replaced", Prompt: dreamFactsJudgePrompt, Runs: []string{stepFactsPrefix}},
			{ID: "save_facts", Title: "Save facts", Description: "Writes the facts that passed onto the topic pages.", Runs: []string{stepFactsPrefix}},
		}},
		{ID: "shared_facts", Title: "Shared facts", Note: "For each parent topic with " + strconv.Itoa(dreamFactsLiftMinTopics) + " or more sub-topics holding facts", Param: ParamKnowledgePages, Steps: []ChartStep{
			{ID: "lift", Title: "Share facts", Description: "States once on the parent topic what several of its sub-topics share.", When: "Only on changes or the first run", Prompt: dreamFactsLiftPrompt, Runs: []string{dreamFactsLiftStep}},
			{ID: "check_shared", Title: "Check shared facts", Description: "Keeps only the shared facts that the facts of the sub-topics support.", When: "Only when a fact is shared", Prompt: dreamFactsJudgePrompt, Runs: []string{dreamFactsLiftStep}},
			{ID: "save_shared", Title: "Save shared facts", Description: "Writes the shared facts that passed onto the parent topic page.", Runs: []string{dreamFactsLiftStep}},
		}},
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
			{ID: "advance_markers", Title: "Remember progress", Description: "Remembers how far it got, so finished work is not repeated and failed work is tried again.", Runs: []string{stepAdvanceMarker, stepAdvanceFactsMarker, stepAdvanceRulesMarker}},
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
