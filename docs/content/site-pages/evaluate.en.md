# Evaluate

> Write your benchmark once. Compare any agent, model, or tool.

Agore Eval separates what you test from who you test into two clean YAML files—giving you reproducible matrices without touching target code.

- **benchmark.yaml (what to test)**: declares cases, external datasets, answer extraction, and scorers. Lock dataset versions with `benchmark sync` so runs stay comparable months later.
- **eval.yaml (who to test)**: declares the agents, models, Skills, and MCP servers under test. Pin shared settings in `base` and fan out variables in `matrix`.

Four composable axes:

- **Agent**: run built-in loops or external CLI agents without adding an SDK.
- **Model**: compare models inside an agent or benchmark raw models directly.
- **Skill**: mount Skill directories alongside a `none` baseline to measure real lift.
- **MCP**: measure how different MCP servers affect task success, latency, and cost.

Scorers & metrics: start with zero-token deterministic scorers (exact, substring, regex, script checks) for repeatable grading, layer in `llm_judge` for open-ended outputs, and use `trials` to roll up `pass@k`, `pass^k`, cost, and latency.

Related references:

- [Evaluation & Model config](https://eval.agore.dev/en/docs/reference/evaluation-config.md)
- [Benchmark config](https://eval.agore.dev/en/docs/reference/benchmark-config.md)
- [Drivers, scorers & metrics](https://eval.agore.dev/en/docs/reference/drivers-and-scorers.md)
