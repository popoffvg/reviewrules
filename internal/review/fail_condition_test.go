package review

import (
	"strings"
	"testing"

	"github.com/popoffvg/reviewrules/internal/rulecatalog"
)

func TestFailConditionSelectsBugs(t *testing.T) {
	const likelyOrCritical FailCondition = "critical || (medium && likely)"
	cases := []struct {
		name       string
		condition  FailCondition
		priority   BugPriority
		likelihood BugLikelihood
		want       bool
	}{
		{"default-passes-low", DefaultFailCondition, BugPriorityLow, BugLikelihoodLikely, false},
		{"default-fails-unlikely-high", DefaultFailCondition, BugPriorityHigh, BugLikelihoodUnlikely, true},
		{"likely-high-fails", likelyOrCritical, BugPriorityHigh, BugLikelihoodLikely, true},
		{"unlikely-high-passes", likelyOrCritical, BugPriorityHigh, BugLikelihoodUnlikely, false},
		{"unlikely-critical-fails", likelyOrCritical, BugPriorityCritical, BugLikelihoodUnlikely, true},
		{"likely-low-passes", likelyOrCritical, BugPriorityLow, BugLikelihoodLikely, false},
		{"missing-rating-is-likely-high", likelyOrCritical, "", "", true},
		{"or-fails-likely-low", "medium || likely", BugPriorityLow, BugLikelihoodLikely, true},
		{"or-fails-unlikely-high", "medium || likely", BugPriorityHigh, BugLikelihoodUnlikely, true},
		{"or-passes-unlikely-low", "medium || likely", BugPriorityLow, BugLikelihoodUnlikely, false},
		{"critical-passes-high", "critical", BugPriorityHigh, BugLikelihoodLikely, false},
		{"not-likely-selects-unlikely", "!likely", BugPriorityLow, BugLikelihoodUnlikely, true},
		{"rule-only-passes-bug", "rule", BugPriorityCritical, BugLikelihoodLikely, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gate := compileFailGate(t, tc.condition)
			if got := gate.failsHypothesis(HypothesisCheck{Verdict: HypothesisVerdictConfirmed, BugPriority: tc.priority, Likelihood: tc.likelihood}); got != tc.want {
				t.Fatalf("%q fails a %q %q bug = %v, want %v", tc.condition, tc.priority, tc.likelihood, got, tc.want)
			}
		})
	}
}

func compileFailGate(t *testing.T, condition FailCondition) FailGate {
	t.Helper()
	gate, err := condition.Compile()
	if err != nil {
		t.Fatal(err)
	}
	return gate
}

func TestFailConditionSelectsRules(t *testing.T) {
	cases := []struct {
		name      string
		condition FailCondition
		severity  rulecatalog.Severity
		want      bool
	}{
		{"rule-finding-is-likely", "critical || (medium && likely)", rulecatalog.SeverityMedium, true},
		{"medium-passes-low", "medium", rulecatalog.SeverityLow, false},
		{"high-passes-medium", "high", rulecatalog.SeverityMedium, false},
		{"bug-only-passes-rule", "bug", rulecatalog.SeverityHigh, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gate := compileFailGate(t, tc.condition)
			if got := gate.failsRule(RuleCheckResult{Verdict: RuleVerdictFail, Severity: tc.severity}); got != tc.want {
				t.Fatalf("%q fails a %s rule = %v, want %v", tc.condition, tc.severity, got, tc.want)
			}
		})
	}
}

func TestFailConditionRefusesABadExpression(t *testing.T) {
	for _, condition := range []FailCondition{"", "medium || likeliy", `"high"`, "medium &&"} {
		t.Run(string(condition), func(t *testing.T) {
			_, err := condition.Compile()
			if err == nil || !strings.Contains(err.Error(), "fail condition compile failed") {
				t.Fatalf("Compile(%q) error = %v; want a compile error", condition, err)
			}
		})
	}
}
