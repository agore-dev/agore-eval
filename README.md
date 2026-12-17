<div align="center">

<a href="https://eval.agore.dev/en">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/banner-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset=".github/assets/banner-light.svg" />
    <img alt="agore-eval — Non-intrusive Evaluation for Agentic AI" src=".github/assets/banner-dark.svg" width="100%" />
  </picture>
</a>

<br />

**English** | [简体中文](README.zh-CN.md)

<br />

[![CI](https://img.shields.io/github/actions/workflow/status/agore-dev/agore-eval/ci.yml?branch=main&style=flat-square&logo=githubactions&logoColor=white&label=CI)](https://github.com/agore-dev/agore-eval/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/agore-dev/agore-eval?style=flat-square&logo=github&label=Release&color=0B6B4B)](https://github.com/agore-dev/agore-eval/releases/latest)
[![Go Version](https://img.shields.io/github/go-mod/go-version/agore-dev/agore-eval?style=flat-square&logo=go&logoColor=white&label=Go&color=007D9C)](go.mod)
[![Platforms](https://img.shields.io/badge/Platforms-macOS%20%7C%20Linux%20%7C%20Windows-152D4F?style=flat-square&logo=linux&logoColor=white)](.goreleaser.yaml)
[![License](https://img.shields.io/github/license/agore-dev/agore-eval?style=flat-square&color=5146B8)](LICENSE)

[![Docs](https://img.shields.io/badge/Docs-eval.agore.dev-0B6B4B?style=flat-square&logo=readthedocs&logoColor=white)](https://eval.agore.dev/en/docs)
[![Stars](https://img.shields.io/github/stars/agore-dev/agore-eval?style=flat-square&logo=github&color=D97706)](https://github.com/agore-dev/agore-eval)
[![PRs Welcome](https://img.shields.io/badge/PRs-welcome-0B6B4B?style=flat-square&logo=github&logoColor=white)](CONTRIBUTING.md)
[![AAIF AgentSkills Spec](https://img.shields.io/badge/Spec-AAIF%20AgentSkills-5146B8?style=flat-square)](https://agentskills.io)
[![X @yufeiminds](https://img.shields.io/badge/X-@yufeiminds-111318?style=flat-square&logo=x&logoColor=white)](https://x.com/yufeiminds)

<p><strong>Non-intrusive, black-box evaluation for Agents, Models, Skills, and MCP servers.</strong></p>

[Documentation](https://eval.agore.dev/en/docs) · [Quick Start](https://eval.agore.dev/en/docs/quickstart) · [Demo](#demo) · [CLI Reference](https://eval.agore.dev/en/docs/reference/cli) · [X @yufeiminds](https://x.com/yufeiminds)

</div>

---

## Overview

**`agore-eval`** is a single-binary, non-intrusive CLI framework for black-box evaluation of **Agents**, **Models**, **Skills**, and **MCP servers**. With zero code changes and no SDK instrumentation, it runs reusable Benchmarks across a four-axis matrix (`agent × model × skill × mcp`), scores every cell uniformly, and persists reproducible, comparable evaluation runs.

It cleanly separates evaluation methodology (**Benchmark**) from evaluated subjects (**Evaluation**), so swapping models, agents, [AAIF AgentSkills](https://agentskills.io), or MCP servers never requires modifying benchmark cases or grading logic.

## Demo

<div align="center">
  <img src="demo/demo.gif" alt="agore-eval end-to-end VHS terminal demo: init, inspect, eval, and report" width="100%" />
  <p><em>End-to-end offline workflow — scaffold a starter Evaluation, validate the matrix, run multi-trial scoring with live progress, and export a self-contained HTML report.</em></p>
</div>

<details>
<summary><strong>More recordings:</strong> matrix inspection &amp; report generation</summary>

<br />

<div align="center">
  <img src="docs/public/docs/terminal/workflow-inspect.gif" alt="agore-eval inspect: environment, matrix tree, and validation summary" width="100%" />
  <p><em>Matrix inspection — validate subject definitions, axis expansion, and environment readiness before execution.</em></p>
  <br />
  <img src="docs/public/docs/terminal/workflow-report.gif" alt="agore-eval report: terminal summary and offline HTML dashboard export" width="100%" />
  <p><em>Report export — render terminal summaries and self-contained interactive HTML dashboards from recorded runs.</em></p>
</div>

</details>

> Explore all guides, examples, and terminal recordings on [eval.agore.dev](https://eval.agore.dev/en).

## Key Features

- **Four-Axis Matrix Evaluation** — Combine `agent`, `model`, `skill`, and `mcp` into clean A/B comparisons over reusable Benchmarks without duplicating test cases.
- **AAIF AgentSkills & MCP Ready** — Evaluate [AAIF AgentSkills](https://agentskills.io) directories (`SKILL.md`) and stdio/HTTP MCP servers against `none` baselines, cleanly paired with standalone [`agore-skill`](https://github.com/agore-dev/agore-skill).
- **True Black-Box Observation** — Capture conversations, tool calls, workspace artifacts, latency, and cost across built-in LLM Proxy and MCP Gateway boundaries with zero SDK instrumentation.
- **Reproducible Reports & CI Gates** — Persist every run for offline replay, inspect results in a self-contained HTML dashboard, and export structured JSON or JUnit for pull request gating.

## Documentation & Community

Visit **[eval.agore.dev](https://eval.agore.dev/en)** for installation instructions, the Quickstart guide, and complete documentation:

| Resource | Description |
| --- | --- |
| [Quickstart](https://eval.agore.dev/en/docs/quickstart) | Install the CLI and complete a zero-key end-to-end evaluation in one minute |
| [Core Concepts](https://eval.agore.dev/en/docs/concepts) | Benchmark/Evaluation split, dual loopback gateways, and black-box boundaries |
| [Skills & MCP Guide](https://eval.agore.dev/en/docs/guides/evaluate-skills-mcp) | Mount AgentSkills directories and MCP servers for clean A/B lift measurement |
| [Scorers & Metrics](https://eval.agore.dev/en/docs/guides/scorers-and-metrics) | Built-in deterministic and LLM scorers, pass@k/pass^k metrics, and cost tracking |
| [CLI Reference](https://eval.agore.dev/en/docs/reference/cli) | Complete command contracts, exit codes, and report formats |
| [AI / Agent Docs (`llms.txt`)](https://eval.agore.dev/llms.txt) | Machine-readable Markdown index of every documentation page |

**Community**: [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md) · [Issues](https://github.com/agore-dev/agore-eval/issues) · [Releases](https://github.com/agore-dev/agore-eval/releases) · [X @yufeiminds](https://x.com/yufeiminds) · [agore.dev](https://agore.dev)

**License**: [Apache-2.0](LICENSE) © 2026 Agore.
