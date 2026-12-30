package flowcheck

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/runs"
)

const (
	notMeasured = "not measured"
	noEntries   = "  none\n"
)

type Report struct {
	Set        string           `json:"set"`
	Cases      []CaseResult     `json:"cases"`
	Categories []CategoryResult `json:"categories"`
	Runs       []Repetition     `json:"runs"`
}

type CaseResult struct {
	Category string        `json:"category"`
	Name     string        `json:"name"`
	Measured int           `json:"measured"`
	Passed   int           `json:"passed"`
	Reasons  []ReasonCount `json:"reasons"`
}

type ReasonCount struct {
	Reason string `json:"reason"`
	Count  int    `json:"count"`
}

type CategoryResult struct {
	Category string `json:"category"`
	Measured int    `json:"measured"`
	Passed   int    `json:"passed"`
}

type Repetition struct {
	Number      int          `json:"number"`
	NotMeasured string       `json:"not_measured,omitempty"`
	Flows       []FlowRun    `json:"flows"`
	Proposals   []Proposal   `json:"proposals"`
	FailedSteps []FailedStep `json:"failed_steps"`

	failures map[string][]string
}

type FlowRun struct {
	Flow   flows.Name  `json:"flow"`
	Calls  int         `json:"model_calls"`
	Status runs.Status `json:"status"`
}

type Proposal struct {
	Reason  string   `json:"reason"`
	Targets []string `json:"targets"`
}

type FailedStep struct {
	Flow  flows.Name `json:"flow"`
	Step  string     `json:"step"`
	Error string     `json:"error"`
}

func newReport(set Set, repetitions []Repetition) Report {
	report := Report{Set: set.Name, Cases: []CaseResult{}, Categories: []CategoryResult{}, Runs: repetitions}
	for _, c := range set.Cases {
		if !slices.ContainsFunc(report.Categories, func(known CategoryResult) bool { return known.Category == c.Category }) {
			report.Categories = append(report.Categories, CategoryResult{Category: c.Category})
		}
	}
	for i := range report.Categories {
		category := &report.Categories[i]
		for _, c := range set.Cases {
			if c.Category != category.Category {
				continue
			}
			result := caseResult(c, repetitions)
			category.Measured += result.Measured
			category.Passed += result.Passed
			report.Cases = append(report.Cases, result)
		}
	}
	return report
}

func caseResult(c Case, repetitions []Repetition) CaseResult {
	result := CaseResult{Category: c.Category, Name: c.Name, Reasons: []ReasonCount{}}
	for _, repetition := range repetitions {
		if repetition.NotMeasured != "" {
			continue
		}
		result.Measured++
		reasons := repetition.failures[c.Name]
		if len(reasons) == 0 {
			result.Passed++
		}
		for _, reason := range reasons {
			index := slices.IndexFunc(result.Reasons, func(known ReasonCount) bool { return known.Reason == reason })
			if index < 0 {
				index = len(result.Reasons)
				result.Reasons = append(result.Reasons, ReasonCount{Reason: reason})
			}
			result.Reasons[index].Count++
		}
	}
	return result
}

func score(passed, measured int) string {
	if measured == 0 {
		return notMeasured
	}
	return strconv.Itoa(passed) + "/" + strconv.Itoa(measured)
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func (r Report) Text() string {
	var out strings.Builder
	for _, c := range r.Cases {
		out.WriteString(c.Category + "  " + c.Name + "  " + score(c.Passed, c.Measured) + "\n")
		for _, reason := range c.Reasons {
			out.WriteString("    " + strconv.Itoa(reason.Count) + "x " + oneLine(reason.Reason) + "\n")
		}
	}

	out.WriteString("\ncategories\n")
	for _, category := range r.Categories {
		out.WriteString("  " + category.Category + "  " + score(category.Passed, category.Measured) + "\n")
	}

	var calls, proposals, failed strings.Builder
	for _, repetition := range r.Runs {
		lead := "  run " + strconv.Itoa(repetition.Number) + ": "
		parts := make([]string, 0, len(repetition.Flows)+1)
		for _, flow := range repetition.Flows {
			parts = append(parts, string(flow.Flow)+" "+strconv.Itoa(flow.Calls)+" ("+string(flow.Status)+")")
		}
		if repetition.NotMeasured != "" {
			parts = append(parts, notMeasured+": "+oneLine(repetition.NotMeasured))
		}
		calls.WriteString(lead + strings.Join(parts, ", ") + "\n")
		for _, proposal := range repetition.Proposals {
			proposals.WriteString(lead + oneLine(proposal.Reason) + " [" + strings.Join(proposal.Targets, ", ") + "]\n")
		}
		for _, step := range repetition.FailedSteps {
			failed.WriteString(lead + string(step.Flow) + " " + step.Step + ": " + oneLine(step.Error) + "\n")
		}
	}

	out.WriteString("\nmodel calls\n" + calls.String())
	out.WriteString("\nproposals\n" + cmp.Or(proposals.String(), noEntries))
	out.WriteString("\nfailed steps\n" + cmp.Or(failed.String(), noEntries))
	return out.String()
}
