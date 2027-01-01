# Run in CI

With `CI=true` the tool reads the `[ci]` case of the user config and writes the JSON report to stdout; the summary goes to stderr. The diff needs the base branch history, so fetch it fully.

```yaml
name: Review
on: pull_request

jobs:
  review:
    runs-on: ubuntu-latest
    permissions:
      contents: read
    steps:
      - uses: actions/checkout@11d5960a326750d5838078e36cf38b85af677262 # v4
        with:
          fetch-depth: 0
          persist-credentials: false
      - uses: actions/setup-go@40f1582b2485089dde7abd97c1529aa768e1baff # v5
        with:
          go-version: stable
      - name: Install reviewrules
        run: go install github.com/popoffvg/reviewrules@<sha or tag>
      - name: Review
        env:
          OPENROUTER_API_KEY: ${{ secrets.OPENROUTER_API_KEY }}
          BASE_REF: ${{ github.base_ref }}
        run: |
          cat > "$RUNNER_TEMP/reviewrules.toml" <<'TOML'
          [ci]
          agent = "openrouter"
          model = "openai/gpt-6-luna"
          hypothesis_model = "openai/gpt-6.1-sol"
          TOML
          reviewrules --config "$RUNNER_TEMP/reviewrules.toml" --base "origin/$BASE_REF" --json-out review.json
```

Replace `<sha or tag>` with a commit SHA or a tag of reviewrules, so that each run uses the same version. `actions/setup-go` puts `$(go env GOPATH)/bin` on `PATH`. Use commit-pinned actions, as in this repo's `.github/workflows/ci.yaml`. To run on a ChatGPT subscription instead, host the LiteLLM proxy near the runners ([shared proxy setup](https://github.com/popoffvg/reviewrules/blob/main/deploy/litellm/README.md)) and set `agent = "fantasy"` and `base_url = "<proxy>/v1"` in the `[ci]` case, with `LITELLM_API_KEY`. The job can also pass `--config` with a user config that the repo commits.

## Keep the sessions

To read what each model call saw and answered, add `--session-dir "$RUNNER_TEMP/reviewrules-sessions"` and upload that folder as an artifact. It holds `parent.json` (the system prompt and the parent session) and one `fork-<id>.json` per fork with the messages after the parent session. The first message of a fork is its prompt, which names the rule or the hypothesis. Only the API backends write these files.

```yaml
      - uses: actions/upload-artifact@ea165f8d65b6e75b540449e92b4886f43607fa02 # v4
        if: always()
        with:
          name: reviewrules-sessions
          path: ${{ runner.temp }}/reviewrules-sessions
```

## Decide what fails the job

Commit the policy in `.reviewrules/settings.toml`:

```toml
fail_on = "critical || (medium && likely)"
fail_on_unanswered = true
```

`fail_on_unanswered` makes missing answers of the rules that `fail_on` selects, and hypothesis generator errors, fail the run. Without it, those errors are warnings. With this `fail_on`, an unlikely bug is reported and fails the review only when it is critical. See [Fail condition](configuration.md#fail-condition) for the names it reads. See [review results](review-results.md) for all exit codes.
