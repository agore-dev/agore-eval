# GitHub Actions

Two composable workflow templates:

```text
agore-eval.yml          # pull_request: run inspect and eval, upload eval-out/
agore-eval-report.yml   # workflow_run: download artifacts, run gate and comment
```

Both templates install the CLI with `agore-dev/setup-agore@v0` and run the Go CLI directly. No custom Action code or build step is required. `agore eval` supports `--github-step-summary` to append the Markdown summary to `GITHUB_STEP_SUMMARY` and `--github-output` to write `run-id` and `run-dir` to `GITHUB_OUTPUT`.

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
agore ci gate --runs-dir runs --policy .agore/gate.yaml --format json
```

Exit code 0 means pass, 1 means a policy violation, and 2 means a configuration or read failure. The JSON output includes `provider` (`local` or `github`) and can be consumed by other pipelines. To report to GitHub, pass `--repo owner/name` plus a token, or provide a GitHub event file.

Ratio metrics in policies (`pass_rate`, `pass@k`, `pass^k`, `mean_score`, `error_rate`, `scorer.<id>`) uniformly use `[0, 1]` float thresholds or explicit percentage strings (such as `"90%"`). Non-ratio metrics such as `cost_usd`, `latency_ms`, and `errors` use their native values. Check Runs no longer generate annotations pointing at `gate.yaml`.

Relative gates are optional and backward compatible. An optional `comparisons` block checks A/B lift against `skill=none` baselines:

```yaml
comparisons:
  skill: pdf
  min_delta_pass_rate: "5%"
  min_delta_mean_score: 0.05
  max_delta_cost_usd: 0.02
  max_delta_latency_ms: 500
```

`rules` can also use `delta_pass_rate`, `delta_mean_score`, `delta_cost_usd`, and `delta_latency_ms` metrics with an optional `skill` selector. When a relative rule has no `skill`/`cell` selector, every matching comparison must pass (the worst lift or highest added cost/latency is checked).

Comment rendering can also be used standalone; its body reuses the `internal/report` Markdown summary directly:

```bash
agore ci comment --runs-dir runs --dry-run --output comment.md
```
