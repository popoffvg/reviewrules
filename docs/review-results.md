# Read a review result

The terminal summary lists each rule check with its severity and rule ID:

| Status | Meaning |
|---|---|
| `PASS` | The check found no violation. |
| `FAIL` | The check reports findings, each with `file:line` and a message. |
| `WARN` | The model gave no usable answer. The JSON rule verdict is `ERROR`. |

Correctness hypotheses get `CONFIRMED`, `REFUTED`, or `UNSURE`. A confirmed hypothesis has a `bug_priority` of `low`, `high`, or `critical`. A short, safe retry with no lasting harm has low priority. A missing or invalid priority defaults to high. It also has a `likelihood` of `likely` or `unlikely`; see [Fail condition](configuration.md#fail-condition) for what each one means. A confirmed hypothesis includes the input that breaks the code, evidence lines, and a proposed fix. An `UNSURE` hypothesis gets a second check in its own fork. A hypothesis that is still `UNSURE` after that check fails the review, and its `missing:` line names what the checker could not decide. Treat findings as review evidence to inspect.

## Exit codes

| Code | Meaning |
|---|---|
| `0` | The review passed its configured policy. |
| `1` | The `fail_on` expression holds for a failed rule or a confirmed bug, a hypothesis stayed undecided, or `fail_on_unanswered` made an unanswered check fail. |
| `2` | The tool could not run, for example because of invalid config, a missing backend, or an oversized diff. |

`fail_on` defaults to `medium`; see [Fail condition](configuration.md#fail-condition). An unanswered rule or hypothesis generator error is a warning by default. With `fail_on_unanswered = true`, unanswered rules that `fail_on` selects and generator errors fail the review. The final `Review failed because:` section names the reasons. After the reasons, the summary tells the reader to answer a finding that is by design or wrong with `--context "<file:line>: <why>"` on the next run. The parent prompt quotes each note under "Author context for this run", and the reviewer checks it against the code: a note does not turn a defect into a pass.

## Usage and cost

The summary prints total token usage, then usage and estimated cost per part (`parent`, `rules`, `correctness`) and model. It ends with the total cost estimate. A model with no configured price contributes nothing to that estimate and is named as unpriced.

The estimate is not a bill. Subscription runs consume plan allowances. The Claude estimate excludes cache writes. Configure per-model prices in the [user config](configuration.md#prices).

## JSON report

```bash
reviewrules --base origin/main --json-out report.json
reviewrules --base origin/main --json-out -
```

With `CI=true` and no `--json-out`, the report goes to stdout. Whenever JSON takes stdout, the human summary goes to stderr.

The correctness usage is available as `correctness.generator_usage`, `correctness.check_usage`, and `correctness.usage`. `cost_estimate.per_part_usd.correctness` holds its cost. `cost_estimate.parts` has one row per part and model. `total_usage` and `cost_estimate.total_usd` cover the whole run.

`fails_run` is `true` on each rule and each hypothesis that fails the run under `fail_on`, and `correctness.generator_fails_run` is `true` when a generator error does. Read these fields to separate a blocking finding from a reported one.

The report's `commit` identifies the current review. Each hypothesis has a `slug` and a `commit` that identifies its original HEAD. A hypothesis with `reused_from` carries the verdict of the earlier run at that commit, and this run did not judge it again.

## Correctness check

The correctness check runs by default. A question keeps its cached verdict while the files that the verdict cites and the notes stay the same. A `--worktree` run checks every question. Checker forks verify the other questions in batches against the current diff. Each question that stays `UNSURE` gets a separate check.

Choose the generator and checker models separately with `hypothesis_model` and `hypothesis_check_model`. To turn correctness off, set `correctness = false` in `.reviewrules/settings.toml`. See [the hypothesis cache](how-a-run-works.md#hypothesis-cache) for when a run can skip generation, and [the verdict cache](how-a-run-works.md#verdict-cache) for when a run reuses a verdict.
