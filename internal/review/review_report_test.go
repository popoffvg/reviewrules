package review

import (
	"encoding/json"
	"strings"
	"testing"

	"charm.land/fantasy"

	"github.com/popoffvg/reviewrules/internal/rulecatalog"
)

func TestReviewFailed(t *testing.T) {
	rule := func(verdict RuleVerdict, severity rulecatalog.Severity) RuleCheckResult {
		return RuleCheckResult{RuleID: "r", Verdict: verdict, Severity: severity}
	}
	cases := []struct {
		name             string
		report           ReviewReport
		failOnUnanswered bool
		want             bool
	}{
		{"all-pass", ReviewReport{Rules: []RuleCheckResult{rule(RuleVerdictPass, rulecatalog.SeverityHigh)}}, false, false},
		{"fail-at-bar", ReviewReport{Rules: []RuleCheckResult{rule(RuleVerdictFail, rulecatalog.SeverityMedium)}}, false, true},
		{"fail-below-bar", ReviewReport{Rules: []RuleCheckResult{rule(RuleVerdictFail, rulecatalog.SeverityLow)}}, false, false},
		{"error-is-warning", ReviewReport{Rules: []RuleCheckResult{rule(RuleVerdictError, rulecatalog.SeverityHigh)}}, false, false},
		{"error-fails-with-flag", ReviewReport{Rules: []RuleCheckResult{rule(RuleVerdictError, rulecatalog.SeverityHigh)}}, true, true},
		{"error-below-bar-with-flag", ReviewReport{Rules: []RuleCheckResult{rule(RuleVerdictError, rulecatalog.SeverityLow)}}, true, false},
		{"generator-error-is-warning", ReviewReport{Correctness: CorrectnessReport{Enabled: true, GeneratorError: "no JSON"}}, false, false},
		{"generator-error-fails-with-flag", ReviewReport{Correctness: CorrectnessReport{Enabled: true, GeneratorError: "no JSON"}}, true, true},
		{"confirmed-hypothesis", ReviewReport{Correctness: CorrectnessReport{
			Enabled:         true,
			HypothesisCheck: []HypothesisCheck{{Verdict: HypothesisVerdictConfirmed}},
		}}, false, true},
		{"unsure-hypothesis", ReviewReport{Correctness: CorrectnessReport{
			Enabled:         true,
			HypothesisCheck: []HypothesisCheck{{Verdict: HypothesisVerdictUnsure}},
		}}, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.report.ReviewFailed(rulecatalog.SeverityMedium, BugPriorityHigh, tc.failOnUnanswered)
			if got != tc.want {
				t.Fatalf("ReviewFailed = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestReviewFailedUsesBugPriorityThreshold(t *testing.T) {
	cases := []struct {
		name      string
		priority  BugPriority
		threshold BugPriority
		want      bool
	}{
		{"low-passes-default", BugPriorityLow, BugPriorityHigh, false},
		{"high-fails-default", BugPriorityHigh, BugPriorityHigh, true},
		{"critical-fails-default", BugPriorityCritical, BugPriorityHigh, true},
		{"low-fails-at-low-threshold", BugPriorityLow, BugPriorityLow, true},
		{"high-passes-critical-threshold", BugPriorityHigh, BugPriorityCritical, false},
		{"critical-fails-at-critical-threshold", BugPriorityCritical, BugPriorityCritical, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := ReviewReport{Correctness: CorrectnessReport{
				Enabled: true,
				HypothesisCheck: []HypothesisCheck{
					{Verdict: HypothesisVerdictConfirmed, BugPriority: tc.priority},
					{Verdict: HypothesisVerdictRefuted, BugPriority: BugPriorityCritical},
				},
			}}
			if got := report.ReviewFailed(rulecatalog.SeverityMedium, tc.threshold, false); got != tc.want {
				t.Fatalf("ReviewFailed = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestReviewFailureReasonsNameTheHypothesis(t *testing.T) {
	report := ReviewReport{Correctness: CorrectnessReport{
		Enabled: true,
		HypothesisCheck: []HypothesisCheck{
			{Hypothesis: Hypothesis{ID: "H2", Slug: "cleanup-releases-foreign-lease", At: "lease.go:84", Question: "Does cleanup release another writer's lease?"}, Verdict: HypothesisVerdictConfirmed, Scenario: "lease taken over before Stat"},
			{Hypothesis: Hypothesis{ID: "H3", Slug: "refuted-one", At: "lease.go:90", Question: "refuted one"}, Verdict: HypothesisVerdictRefuted},
		},
	}}
	reasons := report.ReviewFailureReasons(rulecatalog.SeverityMedium, BugPriorityHigh, false)
	if len(reasons) != 1 {
		t.Fatalf("reasons = %v, want one for cleanup-releases-foreign-lease", reasons)
	}
	want := "hypothesis cleanup-releases-foreign-lease at lease.go:84 is confirmed (high priority): lease taken over before Stat"
	if reasons[0] != want {
		t.Errorf("reason = %q, want %q", reasons[0], want)
	}
}

func TestReviewReportJSONSplitsCorrectnessUsage(t *testing.T) {
	report := ReviewReport{
		Model:       "small",
		RulesUsage:  fantasy.Usage{InputTokens: 1},
		Correctness: CorrectnessReport{Usage: fantasy.Usage{InputTokens: 2}},
	}
	report.Cost = EstimateReviewCost(report, map[string]ModelTokenPrice{"small": {Input: 1}})
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"rules_usage":`, `"check_usage":`, `"per_part_usd":{"rules":`, `"part":"rules"`} {
		if !strings.Contains(string(encoded), field) {
			t.Errorf("report JSON has no %s: %s", field, encoded)
		}
	}
}
