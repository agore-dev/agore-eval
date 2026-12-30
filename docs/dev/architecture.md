# Architecture

> Contributor engineering docs. The user-facing documentation lives at [eval.agore.dev](https://eval.agore.dev/en/docs); these pages describe the repository itself.

## Execution architecture & lifecycle

An evaluation moves from YAML to reports across five stages: load & validate, plan, expand data, execute concurrently, and aggregate reports.

```mermaid
flowchart LR
  L["config.Load<br/>parse & validate"] --> P["Loaded.Plan<br/>axis expansion"]
  P --> C["BenchmarkCases<br/>data expansion"]
  C --> R["runner.Run<br/>parallel execution"]
  R --> S["results & sessions<br/>persist to run dir"]
  S --> Z["report<br/>aggregate & render"]
```

### Separating load, plan, and data expansion

- **`config.Load`**: strictly parses the single-file Evaluation YAML and top-level Agent / Model / MCP / Skill / Benchmark definitions, materializes `provider/model` shorthands to `models.dev:` refs, validates rules, and computes `config_hash` (covering definitions, Skill dirs, MCP configs, and local data files).
- **`Loaded.Plan`**: pure function expanding `cells = agents × models × skills × mcps` with no network I/O; rejects non-`none` Skill/MCP without an Agent axis.
- **`BenchmarkCases`**: loads external datasets (potentially fetching from HuggingFace and checking lockfiles). Separating these three steps lets `inspect --offline` validate definitions completely offline.

### Dual loopback gateways

Model traffic and MCP tool traffic cross separate local loopback gateways and converge into the same `session.jsonl`:

![CLI model requests route via LLM Proxy to upstream models while MCP clients route via MCP Gateway to stdio or HTTP servers, both writing to the same session](../public/docs/diagrams/dual-gateway.svg)

*Model traffic and MCP tool traffic use separate protocol gateways and merge into one session log*

| Gateway | Traffic handled | Records written | Lifecycle |
|---|---|---|---|
| **LLM Proxy** | Model calls from `cli` agents | `model`, `tool.call`, `tool.result`, `usage` | Tied to `cli` subprocess; enforces `max_steps` / `max_usd` live with HTTP 429 |
| **MCP Gateway** | MCP tool calls for `builtin` and `cli` | `mcp:<server>/<tool>` `tool.call` / `tool.result` | Per `lifecycle`: stdio `session` stays alive across turns; `run` shares one instance |

Direct Model runs bypass the Proxy. Every execution path still re-checks `agent.limits` at the end of `runOne`.

### The 11 stages of `runner.runOne`

`runner` owns job isolation and artifact persistence and dispatches execution through `internal/drivers`: `builtin` runs a native ReAct loop over the unified `internal/llm` client, while `cli` and direct model runs use the CLI subprocess and model protocol drivers in the same package:

![Eleven stages of runOne: prepend prompt, prepare workspace, install Skill, write MCP config, render command and env, run setup, invoke driver or builtin, extract answer, run scorers, record snapshot, write result and clean up](../public/docs/diagrams/job-lifecycle.svg)

*Exact runner.runOne sequence: prompt prepending runs before workspace setup and driver dispatch so every path sees the same first-turn input*

- **Concurrency & cancellation**: `--concurrency` sizes the worker pool; each job owns an isolated temp workspace; `store` appends under a mutex. On cancellation, dispatch stops, completed results stay intact, and `finished_at` is omitted.
- **TTY routing**: in a TTY, `eval` renders inline Charm v2 progress on stderr (Bubble Tea v2 without fullscreen, spinner, progress bar, per-Cell table), then prints the static summary on stdout. Non-TTY runs or `--quiet` write plain single-line logs to stderr. `report` prints a Markdown summary to stdout, and `eval` writes a self-contained offline-interactive `report.html` into every run directory.

---

## Run directory & internal formats

All JSON files use deterministic field order and UTC timestamps. Run directories are immutable once written—`--replay` always creates a fresh run directory.

```text
runs/<run-id>/
├── run.json
├── results.jsonl
├── cases.json
├── sessions/
│   └── <session-id>/
│       ├── manifest.json
│       ├── session.jsonl
│       ├── payloads/<sha256>
│       └── workspace/
│           ├── trees/<sha256>.json
│           └── blobs/<sha256>
├── summary.json
├── report.md
└── report.html
```

### `run.json`, `results.jsonl`, and `cases.json`

- **`run.json` (`core.Run`)**: `id` (`run_<timestamp><rand>`), `evaluation`, `version`, `description`, `config_hash`, `source`, `metrics`, `started_at`, `finished_at` (absent if interrupted), `cells`, `trials`, `results_file` (`results.jsonl`).
- **`results.jsonl` (one `core.Result` per line)**: `id`, `run_id`, `case_id`, `trial`, `cell`, `status` (`passed`/`failed`/`error`/`skipped`), `started_at`, `finished_at`, `input`, `final`, `answer`, `error`, `session_id`, `session_path`, `usage`, `scores`, `artifacts`, and optional `cache` (`rollout_hit`, `rollout_key`, `scored_cached`, `saved_cost_usd`, `saved_latency_ms`).
- **`cases.json`**: materialized cases after dataset expansion so report inspection never depends on the original Benchmark file.

### `summary.json` contract

Shared by `eval` and `report --format json` (raw `[0, 1]` scores; 100-point scaling applies only to display layers):

```json
{
  "run": { "id": "run_...", "evaluation": "tiny-mmlu", "trials": 1 },
  "schema": "agore-eval.summary/v1",
  "generated_at": "2026-12-06T10:00:00Z",
  "metrics": ["pass_rate", "mean_score", "cost_usd", "latency_ms"],
  "total": {
    "results": 100,
    "passed": 93,
    "failed": 7,
    "errors": 0,
    "skipped": 0,
    "pass_rate": 0.93,
    "pass_at_k": 0.93,
    "pass_hat_k": 0.93,
    "error_rate": 0,
    "mean_score": 0.93,
    "cost_usd": 0.0324,
    "latency_ms": 610
  },
  "cells": [
    {
      "cell": { "agent": "agore-eval", "model": "deepseek-flash", "skill": "none", "mcp": "none", "benchmark": "tiny-mmlu" },
      "label": "agent=agore-eval model=deepseek-flash",
      "totals": { "results": 100, "passed": 93, "failed": 7, "errors": 0, "skipped": 0, "pass_rate": 0.93, "mean_score": 0.93 },
      "scorers": {
        "exact": { "count": 100, "errors": 0, "passed": 93, "mean": 0.93, "pass_rate": 0.93 }
      }
    }
  ]
}
```

- **`schema`**: fixed to `agore-eval.summary/v1` for the current contract.
- **`comparisons`** (optional): automatic A/B lift rows pairing a `skill=none` (or empty) baseline Cell with `skill=<name>` candidate Cells sharing `(agent, model, mcp)`. Each row carries `baseline`/`baseline_cell`, `candidate`/`candidate_cell`, `skill`, `baseline_pass_rate`/`candidate_pass_rate`/`delta_pass_rate`, `baseline_mean_score`/`candidate_mean_score`/`delta_mean_score`, `baseline_cost_usd`/`candidate_cost_usd`/`delta_cost_usd`, `baseline_latency_ms`/`candidate_latency_ms`/`delta_latency_ms`, and optional `skill_activation_rate` computed from candidate result trajectories (`load_skill` calls or `gen_ai.skill.name` records). Clickable Markdown reports render `## Skill Lift (vs Baseline)` when rows exist.

### Dual-projection sessions & `StateAt`

`session.jsonl` keeps both raw `protocol` events (for replay/audit) and normalized semantic events (for trajectories/grading), sharing content-addressed `payloads/<sha256>` and `workspace/blobs/<sha256>` so large bodies are stored once:

![Raw protocol records and semantic records in session.jsonl share content-addressed payloads](../public/docs/diagrams/session-dual.svg)

*Two projections, one body: payloads and workspace blobs deduplicate by sha256*

- **`manifest.json`**: `schema: "agore-eval.session/v1"`, `session_id`, `trace_id`, `protocol` (`builtin`/`cli`/`model`), `protocol_version`, `semconv: "gen-ai/1.42"`, `config_hash`.
- **`session.jsonl`**: follows OpenTelemetry GenAI semantic conventions (`gen_ai.*` + internal `eval.*`) with `seq`, `ts`, `dur_ms`, `turn`, `type`, `span`, `parent`, `status`, `src`, `attrs`, `payload`.
- **10 record types**: `session.start`, `protocol`, `message`, `model`, `tool.call`, `tool.result`, `usage`, `workspace.change`, `workspace.snapshot`, `error`.
- **State reconstruction (`Session.StateAt(seq)`)**: loads the latest `workspace.snapshot` tree (`workspace/trees/<hash>.json`) at or before `seq` and replays subsequent `workspace.change` events without re-running the agent.

### `benchmark.lock.json`

Co-located with `benchmark.yaml` using schema `agore-eval.benchmark-lock/v1`:

```json
{
  "schema": "agore-eval.benchmark-lock/v1",
  "data": {
    "repo": "MathArena/apex_2025",
    "revision": "ac8a641db12cc87be39e61ea89f2e04c80c5f2e7",
    "config": "default",
    "split": "train",
    "rows": 12,
    "sha256": "..."
  },
  "local": {
    "benchmark.yaml": "...",
    "grader/apex_grader.py": "..."
  }
}
```

`local` hashes `benchmark.yaml` (or `.yml`) and every file under `grader/`, excluding only `.git`, `.venv`, `__pycache__`, `node_modules`, and `.DS_Store`. The converged `internal/benchlock` package owns this format, local scanning, HuggingFace row hashing, and `--apply` sealing; there are no separate ref/sync packages.

### Universal content-addressed cache layout

`internal/cache` implements UCAC Phase 1 behind a minimal `Backend` interface (`HasBlob`, `GetBlob`, `PutBlob`, `GetEntry`, `PutEntry`, `Stats`, `Prune`) so Phase 2 remote backends can reuse the key and materialization layers. The default `LocalStore` roots at `$AGORE_EVAL_CACHE_DIR` or `os.UserCacheDir()/agore-eval/cache/v1`:

```text
<cache-root>/
├── objects/sha256/<ab>/<rest>     # global content-addressed blob pool
├── rollouts/<ab>/<key>.json       # Stage 1 entries (schema agore-eval.rollout-cache/v1)
└── scores/<ab>/<key>.json         # Stage 2 entries (schema agore-eval.score-cache/v1)
```

- Stage 1 keys use schema `agore-eval.rollout-key/v1`; Stage 2 keys use `agore-eval.score-key/v1`. Both hash canonical JSON with domain separation. Rollout entries store the session file bundle as blob references; score entries inline `core.Score`.
- Every write uses `util.WriteFileAtomic` (unique `.tmp-*` in the target directory, then rename). JSON parse failure, schema/key mismatch, or a missing referenced blob returns `cache.ErrMiss`, which the runner treats as a normal cache miss.
- Hits refresh entry mtime; `cache prune` performs age eviction, size eviction by oldest mtime, and mark-and-sweep garbage collection of unreferenced objects.
- `--replay` and cache hits both materialize a self-contained session directory under the new run and share the Stage 2 scorer path.
- `eval` exposes only `--cache <on|off|read|refresh|rollout>` and `--no-cache`; project defaults come from the optional `eval.yaml` top-level `cache.ttl` and `cache.salt`, with `AGORE_EVAL_CACHE_DIR`, `AGORE_EVAL_CACHE_TTL`, and `AGORE_EVAL_CACHE_SALT` environment overrides. `ttl` never enters cache keys, and `salt` enters rollout keys only.

---

## Terminal output & HTML report

All CLI output renders through `internal/ui` (initialized in `internal/cli/root.go` via `ui.Init(noColor)`). **Never hardcode ANSI escape codes or status symbols inside command handlers.**

| Output shape | Widget | Used in |
|---|---|---|
| Tabular data | `ui.NewTable(...)` (`Right`, `Footer`, strips ANSI off-TTY) | `eval`, `models show`, `inspect` |
| Bordered panel | `ui.Panel(title, body, width)` | `inspect` |
| Nested file tree | `ui.Tree` / `ui.FileTree` (`lipgloss/v2/tree`) | `init` |
| Status marks & lines | `ui.StatusMark` / `ui.StatusLine` | `inspect`, `eval`, `init`, `models refresh`, `benchmark sync` |
| Inline live progress | Charm v2 Bubble Tea + bubbles spinner/progress + lipgloss table in `internal/cli/progress.go` | `eval` (TTY, stderr) |
| Self-contained HTML report | `report.HTML(summary)` + embedded `template.html` | `eval`, `report --format html` |

**`Status` marks**: `StatusSuccess` (`✓`), `StatusWarning` (`!`, yellow), `StatusFailure` (`✗`), `StatusError` (`!`, red), `StatusSkipped` (`-`), `StatusInfo` (`·`).

> **Output discipline**: Place verdict lines at the bottom (`✓ ok`, `✓ 1 passed`). Never assemble statuses with `ui.Green` / `ui.Red` in CLI commands so piped and CI output remains clean and scriptable.
