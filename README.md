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
User guide: [English](https://eval.agore.dev/en/docs/user) · [中文](https://eval.agore.dev/zh/docs/user) · Contributor guide: [English](https://eval.agore.dev/en/docs/contributor) · [中文](https://eval.agore.dev/zh/docs/contributor)

## Core model

v2 separates how to evaluate from what is evaluated:

- **Benchmark**: `data + cases + scorers + metrics`; describes the evaluation protocol without binding an execution subject.
- **Evaluation**: fixes axes with `base` and declares variable axes with `matrix`. Axes are `agent`, `model`, `skill`, and `mcp`; `base.benchmark` is fixed.
- **Execution path**: when the `agent` axis is present, the Agent executes; otherwise the Model executes. A `skill` or `mcp` other than `none` requires an Agent.
- **Five definitions**: Evaluation, Benchmark, Agent, Model, and MCP. Skill points directly at a directory containing `SKILL.md`.
- **Two drivers**: Agent supports the `builtin` in-process loop and the `cli` external command-line Agent.
- **Two gateways**: LLM Proxy records `cli` Agent model traffic and enforces live budget circuit breaking. MCP Gateway hosts stdio and HTTP servers and records tool calls.

```yaml
apiVersion: agore-eval/v2
kind: Evaluation
metadata:
  name: mcp-skill-matrix
definitions:
  agents:
    solver: ./agent.yaml
  models:
    mini: models.dev:openai/gpt-4o-mini
  skills:
    pdf: ./skills/pdf
  mcps:
    memory: ./mcp.yaml
  benchmarks:
    tasks: ./benchmark.yaml
base:
  benchmark: tasks
  agent: solver
matrix:
  model: [mini]
  skill: [none, pdf]
  mcp: [none, memory]
trials: 1
```

## Quick start

```bash
# Install
brew install agore-dev/tap/agore-eval

# Scaffold a runnable starter Evaluation and complete inspect → run → report
agore-eval init
agore-eval inspect eval.yaml
agore-eval eval eval.yaml
agore-eval report latest
```

`init` generates `eval.yaml`, `agent-builtin.yaml`, `model-mock.yaml`, and `benchmark.yaml` in the current directory. The default Agent is the built-in `agore-eval`, and the default model is a scripted `mock`. It runs a full Agent loop (prompt → LLM → tool call → tool result → final) without an API key or an external Agent.

More runnable examples are in [Examples](#examples) below. For the full getting-started path, see the [user tutorial](docs/content/docs/zh/user/tutorials/first-eval.mdx).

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
│   └── sync [--offline] [--apply] <ref>  # Check or seal a version lock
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

Global flags: `--out` and `--no-color`. `eval` exits 0 even when cases fail; CI decisions belong to `ci gate`. Execution-layer errors exit 1, and argument or configuration errors exit 2.

## Built-in capabilities

- **Agent drivers**: the `builtin` in-process Agent and the `cli` external command-line Agent.
- **LLM Proxy**: records `cli` Agent model requests, responses, tool calls, and usage, and enforces `max_steps` and `max_usd` in real time.
- **MCP Gateway**: exposes stdio and HTTP MCP servers through a unified local HTTP endpoint with `session` and `run` lifecycles.
- **Model protocols**: OpenAI (including compatible endpoints), Anthropic Messages, Google Generative Language, and mock.
- **Model resolution order**: explicit Model fields → models.dev → error.
- **Scorers**: `exact`, `regex`, `file`, `trajectory`, `llm_judge`, and `command`. `trajectory` supports subset argument matching, `$contains:`, `$regex:`, and `forbidden`.
- **Metrics**: `pass_rate`, `pass@k`, `pass^k`, `mean_score`, `cost_usd`, `latency_ms`, `error_rate`, and `scorer.<id>`. The display layer uses a 100-point scale.
- **Data-driven cases**: local JSONL or HuggingFace datasets-server; `{{ .Row }}` / `{{ .RowIndex }}` expand into cases.
- **Templates**: Agent `driver.command`, `driver.env`, and Scorer `args` support `{{ .Case }}`, `{{ .Model }}`, `{{ .Skill }}`, `{{ .MCP }}`, `{{ .Cell }}`, and other context values.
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

See [`LICENSE`](LICENSE).
