package review

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"charm.land/fantasy"
	"github.com/popoffvg/reviewrules/internal/prompts"
)

func TestHypothesisCheckReportsBugPriority(t *testing.T) {
	cases := []struct {
		name     string
		reply    string
		verdict  HypothesisVerdict
		priority BugPriority
	}{
		{"low-priority-bug", `{"verdict":"CONFIRMED","scenario":"empty input omits the heading","bug_priority":"low"}`, HypothesisVerdictConfirmed, BugPriorityLow},
		{"critical-priority-bug", `{"verdict":"CONFIRMED","scenario":"empty input deletes all records","bug_priority":"critical"}`, HypothesisVerdictConfirmed, BugPriorityCritical},
		{"missing-priority-defaults-high", `{"verdict":"CONFIRMED","scenario":"empty input stops the import"}`, HypothesisVerdictConfirmed, BugPriorityHigh},
		{"invalid-priority-defaults-high", `{"verdict":"CONFIRMED","scenario":"empty input stops the import","bug_priority":"medium"}`, HypothesisVerdictConfirmed, BugPriorityHigh},
		{"numeric-priority-defaults-high", `{"verdict":"CONFIRMED","scenario":"empty input stops the import","bug_priority":1}`, HypothesisVerdictConfirmed, BugPriorityHigh},
		{"refuted-omits-priority", `{"verdict":"REFUTED","bug_priority":"critical"}`, HypothesisVerdictRefuted, ""},
		{"missing-scenario-omits-priority", `{"verdict":"CONFIRMED","bug_priority":"critical"}`, HypothesisVerdictUnsure, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			agent := &hypothesisTestAgent{checkReply: tc.reply}
			check := CheckHypothesesInFork(t.Context(), agent, ForkSettings{}, []Hypothesis{{ID: "H1"}}, prompts.Default())[0]
			if check.Verdict != tc.verdict || check.BugPriority != tc.priority {
				t.Fatalf("hypothesis check = %+v, want verdict %s and priority %q", check, tc.verdict, tc.priority)
			}
			encoded, err := json.Marshal(check)
			if err != nil {
				t.Fatal(err)
			}
			if tc.priority == "" && strings.Contains(string(encoded), `"bug_priority"`) {
				t.Errorf("hypothesis check JSON includes an empty bug priority: %s", encoded)
			}
			if tc.priority != "" && !strings.Contains(string(encoded), fmt.Sprintf(`"bug_priority":%q`, tc.priority)) {
				t.Errorf("hypothesis check JSON has no priority %q: %s", tc.priority, encoded)
			}
		})
	}
}

func TestReviewHypothesesAcrossBranchRuns(t *testing.T) {
	repo := t.TempDir()
	runHypothesisGit(t, repo, "init", "-b", "main")
	runHypothesisGit(t, repo, "config", "user.name", "Review Test")
	runHypothesisGit(t, repo, "config", "user.email", "review@example.invalid")
	runHypothesisGit(t, repo, "config", "commit.gpgsign", "false")
	err := os.Mkdir(filepath.Join(repo, ".reviewrules"), 0o700)
	if err != nil {
		t.Fatal(err)
	}
	writeHypothesisFile(t, repo, ".reviewrules/config.json", "{}\n")
	writeHypothesisFile(t, repo, "base.txt", "base\n")
	firstBranch := "review-branch"
	runHypothesisGit(t, repo, "switch", "-c", firstBranch)
	writeHypothesisFile(t, repo, "first.txt", "first-branch-change\n")
	cfg := ReviewRunConfig{
		RepoRoot: repo, Base: "main", MaxDiffBytes: 100_000, CorrectnessEnabled: true,
		HypothesisCacheDir: t.TempDir(), Parallel: 2,
	}
	first := runHypothesisReview(t, cfg, `{"hypotheses":[{"slug":"first-defect","at":"first.txt:1","question":"Can the first change fail?"}]}`)
	firstCommit := first.report.Commit
	if firstCommit == "" || len(first.agent.generators) != 1 || len(first.report.Correctness.HypothesisCheck) != 1 {
		t.Fatalf("first review = %+v", first.report)
	}
	if got := first.report.Correctness.HypothesisCheck[0].Commit; got != firstCommit {
		t.Errorf("first hypothesis commit = %s, want %s", got, firstCommit)
	}
	again := runHypothesisReview(t, cfg, "")
	if len(again.agent.generators) != 0 || len(again.agent.checks) != 1 || again.report.Correctness.GeneratorUsage.InputTokens != 0 {
		t.Fatal("unchanged review must skip generation and run the old check")
	}

	writeHypothesisFile(t, repo, "second.txt", "second-branch-change\n")
	next := runHypothesisReview(t, cfg, `{"hypotheses":[{"slug":"first-defect","question":"Does the first change fail?"},{"slug":"second-defect","at":"second.txt:1","question":"Can the second change fail?"}]}`)
	if len(next.agent.generators) != 1 || len(next.agent.checks) != 2 {
		t.Fatalf("next review launched %d generators and %d checks", len(next.agent.generators), len(next.agent.checks))
	}
	prompt := next.agent.generators[0]
	for _, fragment := range []string{"+second-branch-change", "first-defect", "Can the first change fail?"} {
		if !strings.Contains(prompt, fragment) {
			t.Errorf("delta prompt lacks %q", fragment)
		}
	}
	if strings.Contains(prompt, "+first-branch-change") {
		t.Error("delta prompt contains the earlier commit's patch")
	}
	checks := next.report.Correctness.HypothesisCheck
	if checks[0].Commit != firstCommit || checks[1].Commit != next.report.Commit || checks[0].ID == checks[1].ID {
		t.Errorf("hypothesis identities do not match their source commits: %+v", checks)
	}

	runHypothesisGit(t, repo, "switch", "-c", "another-branch")
	other := runHypothesisReview(t, cfg, `{"hypotheses":[{"slug":"other-defect","at":"first.txt:1","question":"Can the other branch fail?"}]}`)
	if len(other.agent.generators) != 1 || len(other.agent.checks) != 1 {
		t.Fatal("another branch reused the first branch's hypotheses")
	}
	runHypothesisGit(t, repo, "switch", firstBranch)
	cfg.IncludeWorktree = true
	err = os.WriteFile(filepath.Join(repo, "second.txt"), []byte("dirty-change\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	dirty := runHypothesisReview(t, cfg, `{"hypotheses":[]}`)
	if len(dirty.agent.generators) != 1 || !strings.Contains(dirty.agent.generators[0], "+dirty-change") || len(dirty.agent.checks) != 2 {
		t.Fatal("worktree change did not use the delta from the committed snapshot")
	}
	dirtyAgain := runHypothesisReview(t, cfg, "")
	if len(dirtyAgain.agent.generators) != 0 || len(dirtyAgain.agent.checks) != 2 {
		t.Fatal("unchanged worktree did not reuse the questions and run the checks")
	}
	err = os.WriteFile(filepath.Join(repo, "second.txt"), []byte("later-dirty-change\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	dirtyChanged := runHypothesisReview(t, cfg, `{"hypotheses":[]}`)
	if len(dirtyChanged.agent.generators) != 1 || len(dirtyChanged.agent.checks) != 2 {
		t.Fatal("changed worktree did not regenerate and verify earlier questions")
	}
	if strings.Contains(dirtyChanged.agent.generators[0], "affected by the delta below") {
		t.Error("changed worktree used an incomplete delta for generation")
	}

	runHypothesisGit(t, repo, "switch", "--detach")
	cfg.IncludeWorktree = false
	detached := runHypothesisReview(t, cfg, `{"hypotheses":[{"slug":"other-defect","at":"first.txt:1","question":"Can the other branch fail?"}]}`)
	if len(detached.agent.generators) != 1 || len(detached.agent.checks) != 1 {
		t.Fatal("detached review used the branch's cached questions")
	}
}

func TestReviewHypothesesRejectsAnEmptyFirstList(t *testing.T) {
	repo := t.TempDir()
	runHypothesisGit(t, repo, "init", "-b", "main")
	runHypothesisGit(t, repo, "config", "user.name", "Review Test")
	runHypothesisGit(t, repo, "config", "user.email", "review@example.invalid")
	runHypothesisGit(t, repo, "config", "commit.gpgsign", "false")
	err := os.Mkdir(filepath.Join(repo, ".reviewrules"), 0o700)
	if err != nil {
		t.Fatal(err)
	}
	writeHypothesisFile(t, repo, ".reviewrules/config.json", "{}\n")
	writeHypothesisFile(t, repo, "base.txt", "base\n")
	runHypothesisGit(t, repo, "switch", "-c", "review-branch")
	writeHypothesisFile(t, repo, "first.txt", "first-branch-change\n")
	cfg := ReviewRunConfig{RepoRoot: repo, Base: "main", MaxDiffBytes: 100_000, CorrectnessEnabled: true, HypothesisCacheDir: t.TempDir(), Parallel: 2}
	agent := &hypothesisTestAgent{reply: `{"hypotheses":[]}`}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	report, err := RunReview(t.Context(), logger, func(string) ReviewForkAgent { return agent }, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(report.Correctness.GeneratorError, "hypotheses list is empty") {
		t.Fatalf("generator error = %q; want hypotheses list is empty", report.Correctness.GeneratorError)
	}
}

type hypothesisRun struct {
	report ReviewReport
	agent  *hypothesisTestAgent
}

func runHypothesisReview(t *testing.T, cfg ReviewRunConfig, generatorReply string) hypothesisRun {
	t.Helper()
	agent := &hypothesisTestAgent{reply: generatorReply}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	report, err := RunReview(t.Context(), logger, func(string) ReviewForkAgent { return agent }, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if report.Correctness.GeneratorError != "" {
		t.Fatal(report.Correctness.GeneratorError)
	}
	return hypothesisRun{report: report, agent: agent}
}

func runHypothesisGit(t *testing.T, repo string, args ...string) {
	t.Helper()
	_, err := runGit(t.Context(), repo, args...)
	if err != nil {
		t.Fatal(err)
	}
}

func writeHypothesisFile(t *testing.T, repo string, file string, content string) {
	t.Helper()
	err := os.WriteFile(filepath.Join(repo, file), []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	runHypothesisGit(t, repo, "add", "--", file)
	runHypothesisGit(t, repo, "commit", "-m", "Add "+file)
}

type hypothesisTestAgent struct {
	lock       sync.Mutex
	reply      string
	checkReply string
	generators []string
	checks     []string
}

func (*hypothesisTestAgent) StartParentSession(context.Context, string, ForkSettings) (ForkReply, error) {
	return ForkReply{}, nil
}

func (agent *hypothesisTestAgent) ForkParentSession(_ context.Context, prompt string, _ ForkSettings) (ForkReply, error) {
	agent.lock.Lock()
	defer agent.lock.Unlock()
	if strings.HasPrefix(prompt, "# New task: write correctness hypotheses") {
		agent.generators = append(agent.generators, prompt)
		if agent.reply != "" {
			return ForkReply{Text: hypothesisJSON(agent.reply), Usage: fantasy.Usage{InputTokens: 1}}, nil
		}
	}
	return ForkReply{}, fmt.Errorf("unexpected hypothesis fork: %s", prompt)
}

func (agent *hypothesisTestAgent) ForkHypothesisLedger(_ context.Context, prompt string, _ ForkSettings, hypotheses []Hypothesis) (ForkReply, error) {
	agent.lock.Lock()
	defer agent.lock.Unlock()
	if !strings.HasPrefix(prompt, "# New task: answer the hypothesis ledger") {
		return ForkReply{}, fmt.Errorf("unexpected hypothesis ledger fork: %s", prompt)
	}
	verdicts := make([]string, len(hypotheses))
	for index, hypothesis := range hypotheses {
		agent.checks = append(agent.checks, hypothesis.ID)
		verdict := cmp.Or(agent.checkReply, `{"verdict":"REFUTED"}`)
		verdicts[index] = fmt.Sprintf(`{"id":%q,`, hypothesis.ID) + strings.TrimPrefix(verdict, "{")
	}
	return ForkReply{Text: hypothesisJSON(`{"verdicts":[` + strings.Join(verdicts, ",") + `]}`)}, nil
}

func (*hypothesisTestAgent) AppendToFork(context.Context, string, string, ForkSettings) (ForkReply, error) {
	return ForkReply{}, fmt.Errorf("unexpected hypothesis retry")
}

func hypothesisJSON(reply string) string {
	return "```json\n" + reply + "\n```"
}
