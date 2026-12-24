# Dev setup

> Contributor engineering docs. The user-facing documentation lives at [eval.agore.dev](https://eval.agore.dev/en/docs); these pages describe the repository itself.

`./dx` is the single engineering entrypoint in this repository. Toolchains (Go 1.26.10 and Node 20) are declared in `mise.toml`; when a tool is missing and `mise` is available, `./dx` installs it via `mise x` and re-execs itself.

## Getting started from source

Clone the repository and verify the toolchain:

```bash
git clone https://github.com/agore-dev/agore-eval.git
cd agore-eval
curl https://mise.run | sh
./dx help
```

**`./dx help`**

```text
dx - unified entry point for agore-eval engineering commands

Build and quality
  dx build           build bin/agore-eval
  dx test [args...]  go test (default ./...)
  dx check           vet + test + build (local CI rehearsal)

Evaluation
  dx eval <args...>  pass through to agore-eval subcommands
  dx inspect <file>  check the Evaluation environment and validation result

Docs site
  dx docs-dev        dev server at http://localhost:3000
  dx docs-build      production static export (writes docs/out)
  dx docs-types      type check (next typegen + tsc --noEmit)
```

Build the binary and run an offline example:

```bash
./dx build
./bin/agore-eval version
./dx inspect examples/trajectory/eval.yaml
./dx eval eval examples/trajectory/eval.yaml
./dx report latest
```

`examples/trajectory` uses a `mock` model and runs fully offline. Note the first `eval` after `./dx eval` is the CLI subcommand passed through to `bin/agore-eval`.

Run tests and build the docs site:

```bash
./dx test
./dx test -race ./...
./dx test -run TestRunSkillInstall ./internal/runner
./dx check
```

`./dx check` runs `vet`, `test`, `go build ./...`, and `action-check` (typecheck, build, and Node tests for the TypeScript Action, plus a bundle drift check), printing `dx: check passed (vet + test + build + action)` on success. For the docs site:

```bash
./dx docs-dev     # dev server at http://localhost:3000
./dx docs-types   # next typegen + tsc --noEmit
./dx docs-build   # static export into docs/out + asset verification
```

## `./dx` command reference

All `./dx` commands run from the repo root; commands with `<args...>` forward arguments verbatim.

### Build & quality

| Command | Behavior |
|---|---|
| `./dx build` | Build `bin/agore-eval` with injected tag, short commit, and UTC date (skips if unchanged) |
| `./dx test [args...]` | Run `go test` (default `./...`) |
| `./dx vet` / `./dx lint` | Run `go vet ./...` |
| `./dx fmt` | Run `gofmt -w cmd internal` |
| `./dx check` | Local CI rehearsal: `vet` + `test` + `go build ./...` + `action-check` |
| `./dx release-check` | 12-step pre-release gate (listed below) |
| `./dx clean` | Remove `bin/`, `runs/`, `docs/.next`, `docs/out` |

`./dx release-check` runs in fixed order:

1. `check`
2. `docs-types`
3. `docs-build`
4. `git diff --check`
5. `goreleaser check` (skipped with a notice if not installed)
6. `go mod tidy` (fails if `go.mod` or `go.sum` changes)
7. Build `bin/agore-eval`
8. Run `inspect` on every `examples/*/eval.yaml`
9. `benchmark sync --offline ./examples/tiny-mmlu`
10. `benchmark sync --offline ./examples/matharena-apex`
11. Validate `skills-lock.json` and run `npx -y skills list`
12. Assert a clean Git working tree

### Evaluation, diagrams & docs

| Command | Behavior |
|---|---|
| `./dx eval <args...>` | Ensure fresh binary and forward any `agore-eval` subcommand |
| `./dx inspect <file>` / `./dx report <run>` / `./dx models <args...>` | Shorthand pass-throughs |
| `./dx diagrams` | Run `docs/scripts/render-diagrams.mjs` to render `docs/diagrams/*.excalidraw` into `docs/public/docs/diagrams/*.svg` and copy animated SVGs |
| `./dx demo` | Record `demo/demo.gif` via vhs and sync to `docs/public/demo.gif` (zero API key, offline mock; needs `vhs`, `ffmpeg`, `ttyd`) |
| `./dx docs-snapshots` | Split master tape via `demo/docs/split.py` and render GIFs into `docs/public/docs/terminal/` (`tiny-eval`/`smoke-eval` skip cleanly if `DEEPSEEK_API_KEY` is unset) |
| `./dx docs-install` / `docs-dev` / `docs-build` / `docs-types` | Install deps, preview locally, export static HTML (with LFS pointer checks), and typecheck |
| `./dx action-install` / `action-types` / `action-test` / `action-build` / `action-check` | Install Action deps, typecheck, run Node tests, bundle `action/dist/index.cjs`, and verify the committed bundle matches the TypeScript sources |

## Repository layout & Go packages

### Top-level directories

| Path | Responsibility |
|---|---|
| `action.yml` | GitHub Action metadata with Node 24 runtime entrypoint `action/dist/index.cjs` |
| `action/` | TypeScript Action sources, Node tests, build script, lockfile, and committed bundle |
| `cmd/agore-eval` | CLI entrypoint delegating to `internal/cli` |
| `internal/` | All Go packages |
| `examples/` | 9 runnable evaluation examples |
| `demo/` | vhs tapes for README demo and docs terminal recordings |
| `fixtures/` | Static test and example fixtures |
| `docs/` | Fumadocs documentation site (website sources; contributor docs live in `docs/dev/`) |
| `dx` | Unified engineering entrypoint |

### `internal/` package map

| Package | Responsibility |
|---|---|
| `internal/cli` | Cobra commands, fang rendering, inline Charm v2 progress, output formats |
| `internal/config` | Strict single-file schema loading, 13 validation rules, matrix expansion, templates |
| `internal/core` | `Run`, `Cell`, `Result`, `Score`, `Usage`, `Trajectory` types |
| `internal/runner` | Matrix scheduling, parallel execution, grading, status aggregation |
| `internal/drivers` | Native ReAct `builtin` driver, `cli` driver, direct `model` driver, LLM judge |
| `internal/llm` | Unified protocol-neutral HTTP client (OpenAI-compatible, Anthropic Messages, Google Gemini), mock backend, and live limiter |
| `internal/planes/llmproxy` | Local loopback LLM recording proxy and live budget breaker |
| `internal/planes/mcpgateway` | Unified stdio / HTTP MCP gateway and tool call recorder |
| `internal/planes/sandbox` | Isolated workspace creation and Skill copying |
| `internal/session` | Manifest, JSONL events, payload CAS, workspace trees |
| `internal/trajectory` | Session-to-trajectory extraction and matching |
| `internal/procgroup` | Cross-platform process-group cleanup (`cli` driver & MCP stdio) |
| `internal/models` | `models.dev` fetch/cache and Model resolution priority |
| `internal/store` | Run metadata, `results.jsonl` index, and `latest` resolution |
| `internal/graders` | Built-in scorers (`exact`, `contains`, `regex`, `file`, `trajectory`, `llm_judge`, `command`) |
| `internal/report` | Aggregation, 100-point formatting, MD/HTML/JSON/JUnit renderers, embedded interactive HTML template |
| `internal/dataset` | Local JSONL and HuggingFace pagination loaders |
| `internal/answer` | Five answer extractors (`boxed`, `answer_line`, `last_integer`, `choice`, `regex`) |
| `internal/benchlock` | Converged benchmark lockfile I/O, local file and HuggingFace row hash drift detection, `--apply` sealing |
| `internal/ci` | Gate policy evaluation, GitHub Actions / local detection, GitHub Checks & PR comments |
| `internal/inspect` | Read-only check engine with text, JSON, Markdown, and SARIF output |
| `internal/ui` | Shared CLI widgets (Table, Panel, Tree, Status, theme) |
| `internal/util` | Shared atomic file write and small utility helpers |

**Dependency boundaries**:

- Leaf packages (`answer`, `benchlock`, `dataset`, `llm`, `planes/sandbox`, `procgroup`, `session`, `ui`) depend only on stdlib and third-party modules.
- `runner` orchestrates lower layers through `drivers`, `graders`, `report`, `store`, and `session`; **reverse dependencies are forbidden** (`drivers` → `runner`, `session` → `core`, `report` → `runner`).

## Testing strategy & CI

### Offline isolation

All unit tests run cleanly offline without real API keys:

- Model protocols and proxies use `httptest`.
- Dataset tests use temp JSONL files or `httptest` without touching global cache.
- Shell-dependent tests call `t.Skip` on Windows.

### GitHub Actions CI (`.github/workflows/ci.yml`)

Every push to `main` and every pull request runs three jobs:

| Job | Checks |
|---|---|
| `test` | `./dx vet`, `./dx test -race ./...`, `./dx build`, `./dx docs-types`, `./dx docs-build` |
| `examples` | `inspect` all `examples/*/eval.yaml`, offline lock checks on `tiny-mmlu` & `matharena-apex`, `npx -y skills list` |
| `first-run` | Full `init → inspect → eval → report latest --format json` in a fresh temp directory asserting outputs and recorded tool calls |
