package review

import (
	"fmt"

	"github.com/expr-lang/expr"

	"github.com/popoffvg/reviewrules/internal/rulecatalog"
)

// FailCondition is the fail_on expression, in expr-lang syntax: `critical || (medium && likely)`.
// It holds for a finding that fails the run.
type FailCondition string

// DefaultFailCondition fails the run on a medium rule and on a high bug, likely or not.
const DefaultFailCondition FailCondition = "medium"

// FailGate holds the answer of one FailCondition for every rating a finding can have.
type FailGate struct {
	// FailsUnanswered also fails an ERROR rule that the condition selects, and every generator error.
	FailsUnanswered bool
	fails           map[findingRating]bool
}

// Compile evaluates the condition for every rating, so a bad expression stops the run before any model call.
func (c FailCondition) Compile() (FailGate, error) {
	program, err := expr.Compile(string(c), expr.Env(findingRating{}), expr.AsBool())
	if err != nil {
		return FailGate{}, fmt.Errorf("fail condition compile failed for %q: %w", c, err)
	}
	fails := map[findingRating]bool{}
	for _, rating := range allFindingRatings() {
		holds, err := expr.Run(program, rating)
		if err != nil {
			return FailGate{}, fmt.Errorf("fail condition evaluation failed for %q: %w", c, err)
		}
		fails[rating] = holds.(bool)
	}
	return FailGate{fails: fails}, nil
}

func (g FailGate) failsRule(rule RuleCheckResult) bool {
	isFailure := rule.Verdict == RuleVerdictFail || (rule.Verdict == RuleVerdictError && g.FailsUnanswered)
	return isFailure && g.fails[ruleRating(rule.Severity)]
}

// failsHypothesis always fails an UNSURE hypothesis: it has no rating for the condition to read.
func (g FailGate) failsHypothesis(check HypothesisCheck) bool {
	isFailingBug := check.Verdict == HypothesisVerdictConfirmed && g.fails[bugRating(check.BugPriority, check.Likelihood)]
	return isFailingBug || check.Verdict == HypothesisVerdictUnsure
}

// findingRating is what a FailCondition reads. Each level also holds for the levels above it: a high
// finding is low, medium, and high.
type findingRating struct {
	Low      bool `expr:"low"`
	Medium   bool `expr:"medium"`
	High     bool `expr:"high"`
	Critical bool `expr:"critical"`
	Likely   bool `expr:"likely"`
	Rule     bool `expr:"rule"`
	Bug      bool `expr:"bug"`
}

func allFindingRatings() []findingRating {
	var ratings []findingRating
	for _, severity := range []rulecatalog.Severity{rulecatalog.SeverityLow, rulecatalog.SeverityMedium, rulecatalog.SeverityHigh} {
		ratings = append(ratings, ruleRating(severity))
	}
	for _, priority := range bugPriorities {
		for _, likelihood := range bugLikelihoods {
			ratings = append(ratings, bugRating(priority, likelihood))
		}
	}
	return ratings
}

// ruleRating is always likely: a rule finding quotes a line that is already in the diff.
func ruleRating(severity rulecatalog.Severity) findingRating {
	return findingRating{
		Low:    severity >= rulecatalog.SeverityLow,
		Medium: severity >= rulecatalog.SeverityMedium,
		High:   severity >= rulecatalog.SeverityHigh,
		Likely: true,
		Rule:   true,
	}
}

// bugRating has no medium bug priority, so medium holds from high up.
func bugRating(priority BugPriority, likelihood BugLikelihood) findingRating {
	isHigh := priority.orHigh().rank() >= BugPriorityHigh.rank()
	return findingRating{
		Low:      true,
		Medium:   isHigh,
		High:     isHigh,
		Critical: priority == BugPriorityCritical,
		Likely:   likelihood.orLikely() == BugLikelihoodLikely,
		Bug:      true,
	}
}
