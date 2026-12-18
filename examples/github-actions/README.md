# GitHub Actions

Two composable workflow templates:

```text
agore-eval.yml          # pull_request: run inspect and eval, upload eval-out/
agore-eval-report.yml   # workflow_run: download artifacts, run gate and comment
```

Both templates reference the TypeScript Action `agore-dev/agore-eval` at the repository root directly. The Action runs on the Node 24 runtime, downloads the matching Release archive for the `version` input and verifies its SHA-256 checksum, adds the verified `agore-eval` binary to `PATH`, and then executes the CLI command selected by `command`. Using the Action requires neither Go nor a build step.

Usage:

1. Copy both YAML files into the repository's `.github/workflows/`.
2. Replace `agore-dev/agore-eval@main` with a release tag that includes `action.yml` to pin the Action version. The examples currently point at `main` because `v0.1.0` predates the Action.
3. Pin the `version` input as needed (for example `v0.1.0` or a later release); the Action installs `latest` by default.
4. Change `eval.yaml` to the actual Evaluation path.
5. Put `gate.yaml` at `.agore/gate.yaml`, or set `policy` on the `ci-gate` step.
6. `ci-gate` and `ci-comment` require `github-token: ${{ secrets.GITHUB_TOKEN }}` to report Check Runs and PR comments.

`ci-gate` and `ci-comment` detect the GitHub Actions environment automatically, read the PR number and head SHA from the event, and report when a token is available. The workflows require no `jq` and generate no extra metadata files.

## Why two workflows

The `pull_request` workflow runs PR code and is responsible for evaluation and artifact upload. The example additionally requests `security-events: write` to upload `inspect --format sarif` results. That permission may be restricted on fork PRs, in which case the SARIF upload is skipped while evaluation continues.

The `workflow_run` workflow runs in the default-branch context with `checks: write` and `pull-requests: write`. It only downloads artifacts and reads the default-branch gate policy, without executing PR code.

## Action interface

The Action supports `command: eval`, `inspect`, `report`, `ci-gate`, `ci-comment`, `version`, and `none` (install the binary only). It outputs `bin`, `version`, `run-id`, and `run-dir`. See the CI integration guide on the documentation site for the complete input and output reference.

## Local mode

`ci` recognizes only GitHub Actions and local mode. Non-GitHub environments never call the GitHub API and print results plus exit codes directly:

```bash
agore-eval ci gate --runs-dir runs --policy .agore/gate.yaml --format json
```

Exit code 0 means pass, 1 means a policy violation, and 2 means a configuration or read failure. The JSON output includes `provider` (`local` or `github`) and can be consumed by other pipelines. To report to GitHub, pass `--repo owner/name` plus a token, or provide a GitHub event file.

Ratio metrics in policies (`pass_rate`, `pass@k`, `pass^k`, `mean_score`, `error_rate`, `scorer.<id>`) uniformly use `[0, 1]` float thresholds or explicit percentage strings (such as `"90%"`). Non-ratio metrics such as `cost_usd`, `latency_ms`, and `errors` use their native values. Check Runs no longer generate annotations pointing at `gate.yaml`.

Comment rendering can also be used standalone; its body reuses the `internal/report` Markdown summary directly:

```bash
agore-eval ci comment --runs-dir runs --dry-run --output comment.md
```
