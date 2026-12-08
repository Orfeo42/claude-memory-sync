package lift

import "fmt"

func decideSize(op Op, existing []byte, maxPercent int) Verdict {
	percent := changePercent(string(existing), string(op.Content))
	if percent <= maxPercent {
		return Verdict{Op: op, Decision: DecisionApply, Reason: fmt.Sprintf("small change (%d%%)", percent)}
	}
	return Verdict{Op: op, Decision: DecisionReview, Reason: fmt.Sprintf("large change (%d%%)", percent)}
}
