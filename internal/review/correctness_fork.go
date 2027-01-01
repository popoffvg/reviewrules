package review

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"charm.land/fantasy"
	"github.com/popoffvg/reviewrules/internal/hypothesis"
	"github.com/popoffvg/reviewrules/internal/prompts"
)

// maxHypotheses caps the generator's list; the generator prompt states the same cap.
const maxHypotheses = 12

// HypothesisVerdict is a checker fork's answer to one hypothesis.
type HypothesisVerdict string

// HypothesisVerdict values; HypothesisVerdictUnknown is the zero value and never a checker's answer.
const (
	HypothesisVerdictUnknown   HypothesisVerdict = ""
	HypothesisVerdictConfirmed HypothesisVerdict = "CONFIRMED"
	HypothesisVerdictRefuted   HypothesisVerdict = "REFUTED"
	HypothesisVerdictUnsure    HypothesisVerdict = "UNSURE"
)

// Hypothesis uses the shared question schema in reviews.
type Hypothesis = hypothesis.ReviewHypothesis

// HypothesisCheck is the outcome of one checker fork.
// An error leaves the verdict UNSURE: a failed check never counts as a defect.
type HypothesisCheck struct {
	Hypothesis
	Verdict HypothesisVerdict `json:"verdict"`
	// FailsRun is set by ReviewReport.MarkFailures.
	FailsRun    bool            `json:"fails_run"`
	BugPriority BugPriority     `json:"bug_priority,omitempty"`
	Likelihood  BugLikelihood   `json:"likelihood,omitempty"`
	Evidence    []string        `json:"evidence"`
	Scenario    string          `json:"scenario,omitempty"`
	Edit        string          `json:"edit,omitempty"`
	Error       string          `json:"error,omitempty"`
	Usage       fantasy.Usage   `json:"usage"`
	Requests    []fantasy.Usage `json:"requests,omitempty"`
	// ReusedFrom is the commit of the earlier run that judged this verdict; empty when this run judged it.
	ReusedFrom string `json:"reused_from,omitempty"`
}

type hypothesisListReply struct {
	Hypotheses []Hypothesis `json:"hypotheses"`
}

var hypothesisExample = func() string {
	data, err := json.Marshal(hypothesisListReply{Hypotheses: []Hypothesis{{
		Slug: "empty-input-skips-validation", Hunt: "Boundaries", At: "file:line",
		Question: "Does empty input skip validation?", Look: "the entry point and the validation function",
	}}})
	if err != nil {
		panic(err)
	}
	return string(data)
}()

func hypothesisGeneratorPrompt(text prompts.Set, input prompts.HypothesisGeneratorInput) string {
	input.MaxHypotheses = maxHypotheses
	input.Example = hypothesisExample
	return text.HypothesisGenerator(input)
}

type hypothesisCheckReply struct {
	Verdict     HypothesisVerdict `json:"verdict"`
	BugPriority BugPriority       `json:"bug_priority,omitempty"`
	Likelihood  BugLikelihood     `json:"likelihood,omitempty"`
	Evidence    []string          `json:"evidence"`
	Scenario    string            `json:"scenario"`
	Edit        string            `json:"edit"`
}

// GenerateHypothesesInFork forks the parent session to write at most maxHypotheses questions.
func GenerateHypothesesInFork(
	ctx context.Context,
	agent ReviewForkAgent,
	settings ForkSettings,
	text prompts.Set,
	input prompts.HypothesisGeneratorInput,
) ([]Hypothesis, ForkReply, error) {
	prompt := hypothesisGeneratorPrompt(text, input)
	fork, err := agent.ForkParentSession(ctx, prompt, settings)
	if err != nil {
		return nil, ForkReply{}, fmt.Errorf("hypothesis generator fork failed: %w", err)
	}
	var reply hypothesisListReply
	spent, _, err := forkReplyJSON(ctx, agent, settings, fork, "hypotheses", &reply, text.JSONOnlyRetry)
	if err != nil {
		return nil, spent, fmt.Errorf("hypothesis generator reply: %w", err)
	}
	hypotheses := reply.Hypotheses
	if hypotheses == nil {
		return nil, spent, fmt.Errorf("hypothesis generator reply: expected a hypotheses array")
	}
	if len(hypotheses) > maxHypotheses {
		hypotheses = hypotheses[:maxHypotheses]
	}
	for index := range hypotheses {
		if hypotheses[index].ID == "" {
			hypotheses[index].ID = fmt.Sprintf("H%d", index+1)
		}
	}
	return hypotheses, spent, nil
}

type hypothesisLedgerReply struct {
	Verdicts []hypothesisLedgerVerdict `json:"verdicts"`
}

type hypothesisLedgerVerdict struct {
	ID string `json:"id"`
	hypothesisCheckReply
}

// CheckHypothesesInFork forks the parent once with the whole ledger. The fork is not the generator,
// so the checker does not inherit the generator's reasons for suspecting the code.
// The fork usage is stored on the first check; later checks carry none, so a sum counts the call once.
func CheckHypothesesInFork(
	ctx context.Context,
	agent ReviewForkAgent,
	settings ForkSettings,
	hypotheses []Hypothesis,
	text prompts.Set,
) []HypothesisCheck {
	items := make([]prompts.HypothesisCheckItem, len(hypotheses))
	for index, hypothesis := range hypotheses {
		items[index] = prompts.HypothesisCheckItem{ReviewHypothesis: hypothesis}
	}
	return checkLedgerInFork(ctx, agent, settings, hypotheses, items, text)
}

func checkLedgerInFork(
	ctx context.Context,
	agent ReviewForkAgent,
	settings ForkSettings,
	hypotheses []Hypothesis,
	items []prompts.HypothesisCheckItem,
	text prompts.Set,
) []HypothesisCheck {
	checks := make([]HypothesisCheck, len(hypotheses))
	for index, hypothesis := range hypotheses {
		checks[index] = HypothesisCheck{
			Hypothesis: hypothesis,
			Verdict:    HypothesisVerdictUnsure,
			Evidence:   []string{},
		}
	}
	if len(hypotheses) == 0 {
		return checks
	}
	prompt := text.HypothesisCheck(prompts.HypothesisCheckInput{Hypotheses: items})
	fork, err := agent.ForkHypothesisLedger(ctx, prompt, settings, hypotheses)
	if err != nil {
		for index := range checks {
			checks[index].Error = "hypothesis ledger fork failed: " + err.Error()
		}
		return checks
	}
	var reply hypothesisLedgerReply
	spent, _, err := forkReplyJSON(ctx, agent, settings, fork, "verdicts", &reply, text.JSONOnlyRetry)
	checks[0].Usage, checks[0].Requests = spent.Usage, spent.Requests
	if err != nil {
		for index := range checks {
			checks[index].Error = err.Error()
		}
		return checks
	}
	byID := map[string]hypothesisLedgerVerdict{}
	for _, verdict := range reply.Verdicts {
		byID[verdict.ID] = verdict
	}
	for index := range checks {
		verdict, ok := byID[checks[index].ID]
		if !ok {
			checks[index].Error = "hypothesis ledger reply has no verdict for " + checks[index].ID
			continue
		}
		applyHypothesisVerdict(&checks[index], verdict.hypothesisCheckReply)
	}
	return checks
}

// RecheckUndecidedHypothesis gives one UNSURE check its own checker fork. The prompt row carries
// what the ledger fork gave, so the fork reads the callers that the ledger fork did not read.
func RecheckUndecidedHypothesis(
	ctx context.Context,
	agent ReviewForkAgent,
	settings ForkSettings,
	check HypothesisCheck,
	text prompts.Set,
) HypothesisCheck {
	item := prompts.HypothesisCheckItem{ReviewHypothesis: check.Hypothesis, Undecided: check.UndecidedReason()}
	recheck := checkLedgerInFork(ctx, agent, settings, []Hypothesis{check.Hypothesis}, []prompts.HypothesisCheckItem{item}, text)[0]
	recheck.Usage = AddUsage(check.Usage, recheck.Usage)
	recheck.Requests = append(slices.Clone(check.Requests), recheck.Requests...)
	return recheck
}

// UndecidedReason joins the evidence and the error of an UNSURE check: what the fork could not decide.
func (c HypothesisCheck) UndecidedReason() string {
	parts := slices.Clone(c.Evidence)
	if c.Error != "" {
		parts = append(parts, c.Error)
	}
	if len(parts) == 0 {
		return "the first check gave no evidence and no error"
	}
	return strings.Join(parts, "; ")
}

func applyHypothesisVerdict(check *HypothesisCheck, reply hypothesisCheckReply) {
	switch reply.Verdict {
	case HypothesisVerdictConfirmed, HypothesisVerdictRefuted, HypothesisVerdictUnsure:
		check.Verdict = reply.Verdict
	default:
		check.Error = "hypothesis fork verdict is not CONFIRMED, REFUTED, or UNSURE: " + string(reply.Verdict)
		return
	}
	if reply.Evidence != nil {
		check.Evidence = reply.Evidence
	}
	// A CONFIRMED verdict with no input scenario is a nit, not a defect.
	if check.Verdict == HypothesisVerdictConfirmed && reply.Scenario == "" {
		check.Verdict = HypothesisVerdictUnsure
		check.Error = "CONFIRMED without a scenario; downgraded to UNSURE"
	}
	if check.Verdict == HypothesisVerdictConfirmed {
		check.BugPriority = reply.BugPriority.orHigh()
		check.Likelihood = reply.Likelihood.orLikely()
		check.Scenario = reply.Scenario
		check.Edit = reply.Edit
	}
}
