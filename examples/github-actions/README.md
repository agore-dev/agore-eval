# GitHub Actions

Three composable workflow templates:

```text
agore-eval.yml          # pull_request: run inspect and eval, upload eval-out/
agore-eval-report.yml   # workflow_run: download artifacts, run gate and comment
eval-on-demand.yml      # issue_comment / pull_request_target / workflow_dispatch: on-demand eval with Check Runs
```

Both templates install the CLI with `agore-dev/setup-agore@v0` and run the Go CLI directly. No custom Action code or build step is required. `agore eval` supports `--github-step-summary` to append the Markdown summary to `GITHUB_STEP_SUMMARY` and `--github-output` to write `run_id` and `run_dir` to `GITHUB_OUTPUT`.

Usage:

1. Copy both YAML files into the repository's `.github/workflows/`.
2. Pin `agore-dev/setup-agore@v0` to the setup Action version used by the repository.
3. Change `eval.yaml` to the actual Evaluation path.
4. Put `gate.yaml` at `.agore/gate.yaml`, or set `--policy` on the `ci gate` step.
5. `ci gate` and `ci comment` read `GITHUB_TOKEN` from the environment to report Check Runs and PR comments.

`ci gate` and `ci comment` detect the GitHub Actions environment automatically, read the PR number and head SHA from the event, and report when a token is available. The workflows require no `jq` and generate no extra metadata files.

## Why two workflows

The `pull_request` workflow runs PR code and is responsible for evaluation and artifact upload. The example additionally requests `security-events: write` to upload `inspect --format sarif` results. That permission may be restricted on fork PRs, in which case the SARIF upload is skipped while evaluation continues.

The `workflow_run` workflow runs in the default-branch context with `checks: write` and `pull-requests: write`. It only downloads artifacts and reads the default-branch gate policy, without executing PR code.

## Local mode

`ci` recognizes only GitHub Actions and local mode. Non-GitHub environments never call the GitHub API and print results plus exit codes directly:

```bash
agore eval ci gate --out runs --policy .agore/gate.yaml --format json
```

Exit code 0 means pass, 1 means a policy violation, and 2 means a configuration or read failure. The JSON output includes `provider` (`local` or `github`) and can be consumed by other pipelines. To report to GitHub, pass `--repo owner/name` plus a token environment variable (default `GITHUB_TOKEN`, with `GH_TOKEN` fallback via `--token-env`), or provide a GitHub event file with `--event-path`.

Ratio metrics in policies (`pass_rate`, `pass@k`, `pass^k`, `mean_score`, `error_rate`, `scorer.<id>`) uniformly use `[0, 1]` float thresholds or explicit percentage strings (such as `"90%"`). Non-ratio metrics such as `cost_usd`, `latency_ms`, and `errors` use their native values. Check Runs no longer generate annotations pointing at `gate.yaml`.

`gate.yaml` uses a `check` block (`check.name`) and a flat `rules` list with no schema `version` field; the former flattened check key and gate-level `comparisons` block are removed. Relative gates use `delta_pass_rate`, `delta_mean_score`, `delta_cost_usd`, and `delta_latency_ms` rules with an optional `skill` selector. Thresholds accept `[0, 1]` floats, explicit percentages such as `"5%"`, and USD strings such as `"$0.02"`.

```yaml
check:
  name: agore-eval / gate
rules:
  - metric: errors
    op: "=="
    value: 0
  - metric: delta_pass_rate
    skill: pdf
    op: ">="
    value: "5%"
  - metric: delta_mean_score
    skill: pdf
    op: ">="
    value: "5%"
  - metric: delta_cost_usd
    op: "<="
    value: "$0.02"
  - metric: delta_latency_ms
    op: "<="
    value: 500
```

When a relative rule has no `skill`/`cell` selector, every matching comparison must pass (the worst lift or highest added cost/latency is checked).

Comment rendering can also be used standalone; its body reuses the `internal/report` Markdown summary directly (`--output` has a `-o` alias):

```bash
agore eval ci comment --out runs --dry-run --output comment.md
```

## On-demand evaluation and GitHub Checks

`eval-on-demand.yml` resolves trusted PR triggers with `agore eval ci trigger` (the `agore eval` wrapper dispatches to `agore-eval ci trigger`), runs the evaluation in a read-only job, and reports the lifecycle with `agore eval ci check` plus `agore eval ci comment`. The trigger accepts `issue_comment` with a standalone `/eval` line from `OWNER`, `MEMBER`, or `COLLABORATOR`, `pull_request_target` labels named `run-eval`, and `workflow_dispatch`.

```bash
agore eval ci trigger --event-name issue_comment --event-path event.json --dry-run --format json
agore eval ci check runs/latest/summary.json --policy .agore/gate.yaml --dry-run
agore eval ci check --status completed --conclusion cancelled --title "Agore Eval" --message "Run cancelled" --dry-run
```

The trigger exits `0` with `should_run=false` and a clear `reason` when a comment does not match, comes from an untrusted role, or references a non-open PR. Write scopes stay on the reporting job, the evaluation job has only `contents: read`, and repository secrets should never be exposed to untrusted PR code.
