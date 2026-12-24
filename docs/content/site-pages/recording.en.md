# Recording

> Inspect every step an agent took—without instrumenting it.

Every Agore Eval run automatically records model traffic, MCP tool calls, and workspace artifacts—so you can audit every failure and re-score with zero API spend.

Observation boundary: the harness observes strictly from the outside. LLM Proxy and MCP Gateway record every call in flight while workspace files are captured as verifiable evidence.

- **Full model traffic per turn**: every request, response, token count, and latency is recorded, with cost tallied automatically.
- **MCP tool calls at a glance**: which tool the agent called, with which arguments, and which errors came back—all on a timeline.
- **Workspace artifacts as evidence**: files the agent creates or modifies stay in the workspace as grading evidence—no log parsing.

Zero-cost replay (`--replay`):

1. Run once, record automatically: no extra flags; `agore-eval eval` writes every session, tool call, and artifact to the run directory by default.
2. Iterate on scoring rules: edit answer extraction or scorers in `benchmark.yaml`, or add new metric columns.
3. `--replay` re-scores for zero API cost: re-grade from local recordings and compare old vs. new results without a single external model call.

```bash
agore-eval eval eval.yaml --concurrency 4 --trials 3 --filter smoke
agore-eval eval eval.yaml --replay latest
agore-eval report latest
```

One run, four report shapes:

- **Markdown summary**: print a clean comparison table in the terminal, or paste it into PR comments and reports.
- **Interactive HTML report**: one self-contained file; reopen every model conversation, tool call, and failure in the browser.
- **Structured JSON**: full per-case metrics, latency, and cost for downstream analysis.
- **JUnit XML**: plug into GitHub Actions or any test platform to track pass-rate trends.

Related references:

- [CLI commands](https://eval.agore.dev/en/docs/reference/cli.md)
