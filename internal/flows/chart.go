package flows

const chartApplyID = "apply"

type ChartStep struct {
	ID          string
	Title       string
	Description string
	When        string
	Prompt      string
	BackTo      string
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
		return dreamChart()
	case ProposalApply:
		return proposalApplyChart()
	}
	return []ChartStage{}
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
			{ID: "scan", Title: "Read new files", Description: "Reads the files your machines sent since the last run."},
			{ID: "drop_archived", Title: "Skip archived notes", Description: "Ignores notes that were already archived."},
			{ID: "config_merge", Title: "Merge settings files", Description: "Takes over changed instructions, rules, skills and agents, keeping the newest version of each file."},
			{ID: "sync_lists", Title: "Apply sync lists", Description: "Removes or brings back files when the lists of paths to sync have changed."},
		}},
		{ID: "judge", Title: "Judge", Note: "For each project with new files", Steps: []ChartStep{
			{ID: "judge", Title: "Keep what's new", Description: "Keeps only what is new or updates an existing note.", Prompt: intakeJudgePrompt},
		}},
		{ID: "publish", Title: "Publish", Steps: []ChartStep{
			{ID: "push", Title: "Publish changes", Description: "Saves the new version of the knowledge base so your machines can receive it."},
			{ID: "advance_markers", Title: "Mark as read", Description: "Marks the files as read so they are not read twice, while files that could not be imported are tried again."},
		}},
	}
}

func dreamChart() []ChartStage {
	return []ChartStage{
		{ID: "prepare", Title: "Prepare", Steps: []ChartStep{
			{ID: "unlink_archived", Title: "Remove old links", Description: "Removes links that point to archived notes."},
			{ID: "replay", Title: "Pick projects", Description: "Picks the projects with changed notes or unused notes, and all projects on the first run."},
		}},
		{ID: "notes", Title: "Notes", Note: "For each project to look at", Steps: []ChartStep{
			{ID: "plan", Title: "Plan changes", Description: "Plans which notes to merge, rewrite, move or archive.", When: "Only when the project has changes", Prompt: dreamPlanPrompt},
			{ID: "fidelity", Title: "Check lost facts", Description: "Blocks any planned change that would lose or invent facts, without checking moves or the archiving of unused notes.", When: "Only when there are changes to check", Prompt: dreamFidelityPrompt},
			{ID: chartApplyID, Title: "Apply changes", Description: "Writes the changes that passed and archives unused notes, but skips a project that would archive too much after the first run."},
		}},
		{ID: "topics", Title: "Topics", Note: "For each project with notes to sort", Steps: []ChartStep{
			{ID: "sort", Title: "Sort by topic", Description: "Puts the notes of a project under topics, adding a topic when none fits.", Prompt: dreamTopicsPrompt},
			{ID: "curate", Title: "Arrange topics", Description: "Arranges all topics into a hierarchy and links related ones.", When: "Only when topics changed or too many are top level", Prompt: dreamTopicsCuratePrompt},
		}},
		{ID: "facts", Title: "Facts", Note: "For each topic with new notes", Param: ParamKnowledgePages, Steps: []ChartStep{
			{ID: "extract", Title: "Extract facts", Description: "Turns the new or changed notes of a topic into short facts that name their source notes.", Prompt: dreamFactsPrompt},
			{ID: "lift", Title: "Share facts", Description: "States once on a parent topic what several of its sub-topics share.", When: "Only for parent topics with changed sub-topics", Prompt: dreamFactsLiftPrompt},
			{ID: "check_facts", Title: "Check facts", Description: "Checks the facts after both extracting and sharing, and keeps only those their sources support.", When: "Only when facts are new, replaced or shared", Prompt: dreamFactsJudgePrompt},
		}},
		{ID: "rules", Title: "Rules", Note: "For each topic with new notes", Steps: []ChartStep{
			{ID: "select", Title: "Find related rules", Description: "Picks the existing rules and skills about the same subject.", When: "Only when rules or skills exist", Prompt: dreamRulesSelectPrompt},
			{ID: "write", Title: "Write changes", Description: "Turns lasting lessons from the notes into changes to rules and skills.", Prompt: dreamRulesPrompt},
			{ID: "review", Title: "Review changes", Description: "Blocks weak or unsupported changes before they are written.", Prompt: dreamRulesJudgePrompt},
			{ID: "fix", Title: "Fix changes", Description: "Tries to correct a blocked change and sends it back to the review.", When: "Only when blocked", Prompt: dreamRulesFixPrompt, BackTo: "review"},
			{ID: "settle", Title: "Apply or propose", Description: "Writes the changes that passed, but asks for your approval when a rule would load in every session."},
		}},
		{ID: "skills", Title: "Skills", Note: "Runs only every few days (setting skill_review_days)", Steps: []ChartStep{
			{ID: "choose", Title: "Choose skills", Description: "Looks across all skills for ones to merge, split, generalise or retire.", Prompt: dreamSkillsReviewPrompt},
			{ID: "rewrite", Title: "Rewrite skills", Description: "Writes the new text of the chosen skills.", When: "Not for a retirement", Prompt: dreamSkillsRewritePrompt},
			{ID: "check_skills", Title: "Check skills", Description: "Blocks a change that would lose or invent instructions.", Prompt: dreamSkillsJudgePrompt},
			{ID: "propose", Title: "Ask for approval", Description: "Sends each change that passed to you as a proposal to approve."},
		}},
		{ID: "publish", Title: "Publish", Steps: []ChartStep{
			{ID: "rebuild", Title: "Rebuild topic pages", Description: "Brings the topic pages and their index up to date."},
			{ID: "push", Title: "Publish changes", Description: "Saves the new version of the knowledge base so your machines can receive it."},
			{ID: "advance_markers", Title: "Remember progress", Description: "Remembers how far it got, so finished work is not repeated and failed work is tried again."},
		}},
	}
}

func proposalApplyChart() []ChartStage {
	return []ChartStage{
		{ID: "prepare", Title: "Prepare", Steps: []ChartStep{
			{ID: "expire", Title: "Expire old proposals", Description: "Closes proposals that nobody decided on within 14 days."},
		}},
		{ID: chartApplyID, Title: "Apply", Steps: []ChartStep{
			{ID: chartApplyID, Title: "Write approved proposals", Description: "Writes each approved proposal into the knowledge base."},
		}},
		{ID: "cleanup", Title: "Clean up", Note: "Only for approved skill proposals", Steps: []ChartStep{
			{ID: "cleanup", Title: "Trim old notes", Description: "Deletes or trims the notes that the new skill cites as evidence.", When: "Only when the skill cites notes", Prompt: applyCleanupPrompt},
		}},
	}
}
