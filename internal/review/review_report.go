package review

import (
	"fmt"
	"slices"

	"charm.land/fantasy"
)

// ReviewReport is the JSON a run writes. Rules skipped by scope are listed by id, not checked.
type ReviewReport struct {
	Base                 string `json:"base"`
	Commit               string `json:"commit,omitempty"`
	Model                string `json:"model"`
	HypothesisModel      string `json:"hypothesis_model"`
	HypothesisCheckModel string `json:"hypothesis_check_model"`
	// RuleDirs are the rule folders the run read, the root one first.
	RuleDirs       []string          `json:"rule_dirs"`
	ChangedFiles   []string          `json:"changed_files"`
	SkippedRuleIDs []string          `json:"skipped_rule_ids"`
	Rules          []RuleCheckResult `json:"rules"`
	Correctness    CorrectnessReport `json:"correctness"`
	ParentUsage    fantasy.Usage     `json:"parent_usage"`
	// ParentRequests is the usage of each model request of the parent session, when the backend reports them.
	ParentRequests []fantasy.Usage    `json:"parent_requests,omitempty"`
	RulesUsage     fantasy.Usage      `json:"rules_usage"`
	TotalUsage     fantasy.Usage      `json:"total_usage"`
	Cost           ReviewCostEstimate `json:"cost_estimate"`
}

// CorrectnessReport holds the generator outcome and one check per hypothesis.
type CorrectnessReport struct {
	Enabled        bool   `json:"enabled"`
	GeneratorError string `json:"generator_error,omitempty"`
	// GeneratorFailsRun is set by ReviewReport.MarkFailures.
	GeneratorFailsRun bool            `json:"generator_fails_run"`
	GeneratorUsage    fantasy.Usage   `json:"generator_usage"`
	GeneratorRequests []fantasy.Usage `json:"generator_requests,omitempty"`
	CheckUsage        fantasy.Usage   `json:"check_usage"`
	// Usage is GeneratorUsage plus CheckUsage.
	Usage           fantasy.Usage     `json:"usage"`
	HypothesisCheck []HypothesisCheck `json:"hypotheses"`
}

// MarkFailures returns the report with FailsRun set on each check that the gate fails.
func (r ReviewReport) MarkFailures(gate FailGate) ReviewReport {
	r.Rules = slices.Clone(r.Rules)
	for index, rule := range r.Rules {
		r.Rules[index].FailsRun = gate.failsRule(rule)
	}
	r.Correctness.HypothesisCheck = slices.Clone(r.Correctness.HypothesisCheck)
	for index, check := range r.Correctness.HypothesisCheck {
		r.Correctness.HypothesisCheck[index].FailsRun = gate.failsHypothesis(check)
	}
	r.Correctness.GeneratorFailsRun = gate.FailsUnanswered && r.Correctness.Enabled && r.Correctness.GeneratorError != ""
	return r
}

// ReviewFailureReasons lists one line per check that MarkFailures marked. No reasons means that the run passes.
func (r ReviewReport) ReviewFailureReasons() []string {
	var reasons []string
	for _, rule := range r.Rules {
		if rule.FailsRun {
			reasons = append(reasons, rule.failureReason())
		}
	}
	if r.Correctness.GeneratorFailsRun {
		reasons = append(reasons, "hypothesis generator gave no answer: "+r.Correctness.GeneratorError)
	}
	for _, check := range r.Correctness.HypothesisCheck {
		if check.FailsRun {
			reasons = append(reasons, check.failureReason())
		}
	}
	return reasons
}

func (c RuleCheckResult) failureReason() string {
	if c.Verdict == RuleVerdictError {
		return fmt.Sprintf("rule %s (%s) gave no answer: %s", c.RuleID, c.Severity, c.Error)
	}
	return fmt.Sprintf("rule %s (%s) failed with %d finding(s)", c.RuleID, c.Severity, len(c.Findings))
}

func (c HypothesisCheck) failureReason() string {
	if c.Verdict == HypothesisVerdictUnsure {
		return fmt.Sprintf("hypothesis %s at %s is undecided after the recheck: %s Missing: %s", c.Slug, c.At, c.Question, c.UndecidedReason())
	}
	return fmt.Sprintf("hypothesis %s at %s is confirmed (%s priority, %s): %s", c.Slug, c.At, c.BugPriority.orHigh(), c.Likelihood.orLikely(), c.Scenario)
}
