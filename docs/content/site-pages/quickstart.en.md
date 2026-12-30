# Quickstart

> Run your first offline report in a minute, then wire up real models and CI.

No API keys needed: walk through init, inspect, eval, and report locally first, then plug in real benchmarks and GitHub Actions gates.

## Step 1 · Install

One binary—no Python runtime to wrangle.

```bash
brew install --cask agore-dev/tap/agore-eval
agore-eval version
```

Or download the prebuilt archive for your OS and architecture from [GitHub Releases](https://github.com/agore-dev/agore-eval/releases), extract it, and put `agore-eval` on your `PATH`.

## Step 2 · Walkthrough

Zero-key local run:

```bash
mkdir first-eval && cd first-eval
agore-eval init
agore-eval inspect eval.yaml
agore-eval eval eval.yaml
agore-eval report latest
```

Real dataset (tinyMMLU smoke):

```bash
agore-eval inspect eval.yaml
agore-eval eval eval.yaml --limit 3 --concurrency 1
agore-eval report latest
agore-eval eval eval.yaml
```

GitHub Actions gate: install the CLI with `agore-dev/setup-agore@v0` to split the read-only eval workflow from the reporting workflow that reads `.agore/gate.yaml` from the default branch. `agore eval` supports `--github-step-summary` and `--github-output`, `agore eval ci gate` blocks regressions, and `agore eval ci comment` keeps one aggregated PR comment updated. `examples/github-actions` ships the policy and both workflow templates.

## Next steps

- [Evaluate](https://eval.agore.dev/en/evaluate): two-file design and comparison matrix.
- [Recording](https://eval.agore.dev/en/recording): automatic recording and zero-cost replay.
- [Docs overview](https://eval.agore.dev/en/docs.md): CLI and config reference.
