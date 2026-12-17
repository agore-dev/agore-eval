# Agore Eval

<p align="center">
  <a href="https://github.com/agore-dev/agore-eval/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/agore-dev/agore-eval/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/agore-dev/agore-eval/releases"><img alt="Release" src="https://img.shields.io/github/v/release/agore-dev/agore-eval"></a>
  <a href="https://github.com/agore-dev/agore-eval/blob/main/go.mod"><img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/agore-dev/agore-eval"></a>
  <a href="https://github.com/agore-dev/agore-eval/blob/main/LICENSE"><img alt="License" src="https://img.shields.io/github/license/agore-dev/agore-eval"></a>
  <a href="https://github.com/agore-dev/agore-eval/actions/workflows/codeql.yml"><img alt="CodeQL" src="https://github.com/agore-dev/agore-eval/actions/workflows/codeql.yml/badge.svg"></a>
</p>

<p align="center"><a href="./README.md">English</a> · <a href="./README.zh-CN.md">简体中文</a></p>

Black-box evaluation for Agents, Models, Skills, and MCP: run a reusable Benchmark across a matrix of four axes, score every cell with unified scorers, and store reproducible evaluation runs.

![Agore Eval terminal demo](demo/demo.gif)

<!-- Re-record: ./dx demo (vhs script demo/demo.tape; dependencies in demo/README.md) -->

Documentation site: [eval.agore.dev](https://eval.agore.dev/en) (bilingual English / 中文, source in [`docs/`](docs/)).
Docs: [English](https://eval.agore.dev/en/docs) · [中文](https://eval.agore.dev/zh/docs) · Quickstart: [English](https://eval.agore.dev/en/docs/quickstart) · [中文](https://eval.agore.dev/zh/docs/quickstart) · Contributing: [English](https://eval.agore.dev/en/docs/contributing/dev-setup) · [中文](https://eval.agore.dev/zh/docs/contributing/dev-setup)

## Core model

A single clean-break YAML schema separates evaluation protocol from subjects:

- **Evaluation**: top-level `name`, `agents`, `models`, `skills`, `mcps`, `benchmark`, `trials`, with `base` fixing axes and `matrix` expanding axes. Axes are `agent`, `model`, `skill`, and `mcp`.
- **Definitions**: `agents`, `models`, `skills`, `mcps`, and `benchmark` accept inline mappings or relative file references (a Skill points directly at a directory containing `SKILL.md`).
- **Execution path**: when the `agent` axis is present, the Agent executes; otherwise the Model executes. A `skill` or `mcp` other than `none` requires an Agent.
- **Two Agent drivers**: `builtin` (native ReAct loop over the unified protocol-neutral LLM client) and `cli` (external command-line Agent).
- **Two gateways**: the LLM Proxy records `cli` Agent model traffic and enforces live `max_steps`/`max_usd` circuit breaking; the MCP Gateway hosts standard Streamable HTTP stdio and HTTP backends and records tool calls.
- **Unified `internal/llm`**: OpenAI-compatible, Anthropic Messages, and Google Gemini protocols over plain `net/http`, plus the single scripted `mock` backend.

```yaml
name: mcp-skill-matrix
trials: 1
agents:
  solver:
    driver: builtin
    tools: [read_file, write_file, list_dir, shell]
    limits:
      max_steps: 12
      max_usd: 0.50
models:
  mini: models.dev:openai/gpt-4o-mini
  mock:
    protocol: mock
    script:
      - text: "final answer"
skills:
  pdf: ./skills/pdf
mcps:
  memory: ./mcp.yaml
benchmark: ./benchmark.yaml
base:
  agent: solver
matrix:
  model: [mini]
  skill: [none, pdf]
  mcp: [none, memory]
```

## Quick start

```bash
# Install
brew install --cask agore-dev/tap/agore-eval

# Scaffold a runnable single-file Evaluation and run inspect → eval → report
agore-eval init
agore-eval inspect eval.yaml
agore-eval eval eval.yaml
agore-eval report latest --format html -o report.html
```

`init` generates a single minimal `eval.yaml` with inline Agent, Model, and Benchmark definitions. The default Agent uses the `builtin` driver and the default Model is a scripted `mock`. It runs a full Agent loop (prompt → LLM → tool call → tool result → final) without an API key or external Agent. `eval` writes `report.html`, `report.md`, and `summary.json` into every run directory. The HTML report is a self-contained shadcn/ui + Recharts dashboard (source in [`web/report/`](web/report/README.md)) with global filters, Cell comparisons, a Case × Cell matrix, and per-trial drill-down.

More runnable examples are in [Examples](#examples) below. For the full getting-started path, see the [quickstart](docs/content/docs/en/quickstart.mdx).

## CLI

```text
agore-eval
├── init                                  # Scaffold a runnable starter Evaluation
├── inspect <evaluation.yaml>             # Inspect the environment and validation results
├── eval <evaluation.yaml> [flags]        # Run an evaluation and persist its results
├── report <run-id|run-dir|latest> [--format md|html|json|junit] [-o FILE]
├── ci
│   ├── gate [run]                        # Judge by gate policy and report a Check Run
│   └── comment [run]                     # Create or update a pull request comment
├── benchmark
│   └── sync [--offline] [--apply] <path> # Check or reseal benchmark.lock.json
├── models
│   ├── show [query] [--provider ID] [--limit N]
│   └── refresh
├── completion [bash|zsh|fish|powershell] # Generate a shell completion script
└── version
```

`eval` flags:

| Flag | Default | Description |
|---|---|---|
| `--concurrency` | CPU count, at most 8 | Number of parallel results. |
| `--trials` | Evaluation `trials` | Overrides the repeat count. |
| `--filter` | empty | Regex matching case IDs or tags. |
| `--limit` | `0` | Runs only the first N cases after filtering. |
| `--replay` | empty | Re-scores recorded results from an existing run without executing the subject. |
| `--offline` | `false` | Uses only the cache directory. Custom Models can still run without a cache. |
| `--keep-workspace` | `false` | Keeps case working directories. |
| `--quiet` | `false` | Suppresses per-case progress. |

Global flags: `--out` and `--no-color`. `eval` exits 0 even when cases fail; CI decisions belong to `ci gate`. On a TTY, `eval` shows inline Charm v2 progress (spinner, progress bar, per-Cell table); non-TTY or `--quiet` degrades to single-line plain text on stderr. Execution-layer errors exit 1, and argument or configuration errors exit 2.

## Built-in capabilities

- **Agent drivers**: the `builtin` in-process Agent and the `cli` external command-line Agent.
- **LLM Proxy**: records `cli` Agent model requests, responses, tool calls, and usage, and enforces `max_steps` and `max_usd` in real time.
- **MCP Gateway**: exposes stdio and HTTP MCP servers through a unified local HTTP endpoint with `session` and `run` lifecycles.
- **Model protocols**: OpenAI (including compatible endpoints), Anthropic Messages, Google Generative Language, and mock.
- **Model resolution order**: explicit Model fields → models.dev → error.
- **Scorers**: `exact`, `regex`, `file`, `trajectory`, `llm_judge`, and `command`. `trajectory` supports subset argument matching, `$contains:`, `$regex:`, and `forbidden`.
- **Metrics**: `pass_rate`, `pass@k`, `pass^k`, `mean_score`, `cost_usd`, `latency_ms`, `error_rate`, and `scorer.<id>`. The display layer uses a 100-point scale.
- **Data-driven cases**: local JSONL or HuggingFace datasets-server; `{{ .Row }}` / `{{ .RowIndex }}` expand into cases.
- **Templates**: Agent `command`, `env`, and Scorer `args` support `{{ .Case }}`, `{{ .Model }}`, `{{ .Skill }}`, `{{ .MCP }}`, `{{ .Cell }}`, and other context values.
- **Reports**: Markdown, HTML, JSON, and JUnit. JSON preserves raw `[0,1]` values for scripted decisions.
- **models.dev**: `models refresh` and `models show`, with a 24-hour cache that remains available offline.

## Examples

| Directory | Contents |
|---|---|
| [`examples/tiny-mmlu`](examples/tiny-mmlu) | **Recommended default demo**: 100 tinyMMLU questions, about $0.03 off-peak or $0.06 peak per run |
| [`examples/model`](examples/model) | Custom Model and internal gateway parameters; Model evaluation |
| [`examples/data`](examples/data) | Expand cases from local JSONL |
| [`examples/skill`](examples/skill) | Skill directory installation and `SKILL_DIR` injection |
| [`examples/mcp`](examples/mcp) | stdio MCP Server, cross-turn calls, and MCP tool trajectories |
| [`examples/trajectory`](examples/trajectory) | Multi-turn cases plus tool trajectory matching, at zero cost |
| [`examples/workspace`](examples/workspace) | File workspace and trajectory matching |
| [`examples/matharena-apex`](examples/matharena-apex) | MathArena Apex 2025: 12 very hard problems |
| [`examples/github-actions`](examples/github-actions) | GitHub Actions workflow templates (CI example, not a runnable Evaluation) |

## Development

All engineering commands run through `./dx` at the repository root. The toolchain is supplied by [mise](https://mise.jdx.dev) from `mise.toml`.

```bash
curl https://mise.run | sh

./dx build
./dx inspect examples/trajectory/eval.yaml
./dx eval eval examples/mcp/eval.yaml
./dx report latest
./dx models show openai
./dx check          # vet + test + build
./dx release-check  # pre-release checks (docs, examples, lock, skills)
./dx docs-dev       # http://localhost:3000
```

Commit discipline is described in [`AGENTS.md`](AGENTS.md): local commits only; pushing and releasing are performed by maintainers.

## License

Apache License 2.0 — see [`LICENSE`](LICENSE).
