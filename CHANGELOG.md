# Changelog

All notable changes to this project are documented here.

The format follows [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/), and versioning follows [Semantic Versioning](https://semver.org/lang/zh-CN/).

## [Unreleased]

## [0.5.0] - 2026-12-31

### Added

- **Two-stage universal content-addressed cache (UCAC Phase 1)**: New `internal/cache` package with a minimal `Backend` interface (`HasBlob`, `GetBlob`, `PutBlob`, `GetEntry`, `PutEntry`, `Stats`, `Prune`) and a two-level-sharded `LocalStore` under the user cache directory (`agore-eval/cache/v1`, overridable by `AGORE_EVAL_CACHE_DIR`) with atomic writes, approximate LRU entry mtime refresh, corrupt-entry and missing-blob fallback to a miss, and mark-and-sweep orphan object pruning.
  - **Stage 1 Rollout cache (`ComputeRolloutKey`)**: Canonical JSON plus domain separation (`agore-eval.rollout-key/v1`) covering per-driver implementation version, normalized Agent definition, resolved Model definition, benchmark prompt, case system/turns/setup, fixture tree hash, current-Cell Skill tree hash (or null for `none`), current-Cell MCP configuration, trial, and cache salt. Secrets, auth headers, sensitive environment variables, run/session IDs, temporary paths, timestamps, concurrency/rate-limit/retry/timeout settings, YAML comments, unrelated matrix members, scorers, rubrics, expected answers, and expected trajectories are excluded. Entries are written only for error-free runs without `max_usd`/`max_steps` limit breakers. Cache hits materialize session, manifest, payloads, workspace trees, and blobs into the current run directory with hard-link-first copy fallback so every run stays self-contained.
  - **Stage 2 per-scorer cache (`ComputeScoreKey`)**: Replaces the legacy `runs/.cache/judge` files and in-memory judge cache. Covers `llm_judge` and `command` with domain separation (`agore-eval.score-key/v1`), real judge system prompt SHA-256 and truncation constants, rollout evidence, normalized scorer specs, external rubric content hashes, command script and script-directory tree hashes, full resolved judge model definitions (provider/id/protocol/base URL/temperature/max tokens/extra/non-secret headers), and sample count. In-memory scorers recompute directly, and only `status=scored` entries persist.
  - **Usage fidelity and observability**: Cache hits preserve input/output tokens, subject and judge cost, steps, and latency so Skill Lift and relative CI gates remain accurate. `core.Result` gains `cache` (`rollout_hit`, `rollout_key`, `scored_cached`, `saved_cost_usd`, `saved_latency_ms`); `summary.json`, Markdown reports, terminal output, CI checks, and PR comments display a `Cache: X/Y rollouts hit, saved $... / ~...` line.
  - **CLI flags and management commands**: `eval` adds `--cache <on|off|read|refresh|rollout>` (default `on`) and `--no-cache`. `read` performs read-only caching, `refresh` skips reads and overwrites entries, and `rollout` reuses rollout trajectories while rescoring cacheable scorers and writing updated score entries. Optional `eval.yaml` top-level `cache.ttl` and `cache.salt` provide project defaults, with `AGORE_EVAL_CACHE_DIR`, `AGORE_EVAL_CACHE_TTL`, and `AGORE_EVAL_CACHE_SALT` environment overrides. `cache stats [--json]`, `cache prune [--max-size 2GB] [--max-age 30d] [--dry-run]`, and `cache clear` manage the local cache without per-command directory or scope flags.
- **Bilingual cache documentation and CI cache sharing**: Added English and Chinese Cache reference pages, updated CLI reference and on-demand CI guides, and extended `examples/github-actions/eval-on-demand.yml` with `actions/cache@v4` cross-PR default-branch sharing via `restore-keys`, `AGORE_EVAL_CACHE_TTL: 14d`, and `agore eval cache prune --max-size 2GB --max-age 30d`.

### Security

- **Cache correctness and hardening**: `ComputeScoreKey` now deep-copies scrubbed values so caller scorer args and expected maps are never mutated; base URL normalization strips userinfo and sensitive query parameters (including MCP URLs); sensitive-name detection covers pass/pwd/credential/bearer/cookie/session/private/sign/PAT/JWT tokens. `materializeBlob` verifies regular-file type and SHA-256 before hard-linking, cache directories use `0700` with `0600` entries and read-only `0444` blobs, `DefaultDir` fallback binds the current UID, internal cache access uses `os.OpenRoot`, and `Prune` holds a dedicated file lock, deletes expired entries before reclaiming orphan blobs past a 5-minute grace period, and TTL now follows record `created_at` instead of mtime. `util.WriteFileAtomic` no longer hides rename failures (CAS callers use `WriteFileAtomicOnce`), `session.Materialize` rejects non-regular entries, and `CommandScriptInfo` hashes interpreter-invoked scripts.
- **Credential isolation and sandbox boundaries**: Host model API keys are no longer injected via `AGORE_EVAL_MODEL_API_KEY` or `.Model.APIKey`, scorer templates no longer receive the host environment, and CLI agents, case setup, MCP stdio servers, builtin shell, and command graders use a strict base environment with isolated `HOME`/`TMPDIR`. Workspace restore, snapshots, builtin file tools, skill installation, and graders all use `os.OpenRoot` with symlink rejection, size limits, and quotas; rubrics no longer fall back to untrusted workspaces and glob matching is memoized.
- **Gateway auth, redaction, and supply chain**: `llmproxy` and `mcpgateway` use 256-bit random per-run tokens (session-bound for MCP) with constant-time validation, protocol locking, and a tightened header whitelist; MCP stdio multiplexes concurrent requests with bounded stderr. New `internal/redact` scrubs known secrets and common credential prefixes in session records, proxy URLs, persisted results, and CI rendering. Known provider endpoints/API-key env names are pinned against remote catalog data, external providers must use HTTPS with valid env names, dataset cache keys use full SHA-256 with limits and `0600` writes, and benchmark locks block extra unlocked grader files. On-demand CI checks out the resolved `head_sha` with `actions/cache/restore@v4 --cache=read`, hardens comment upsert/URL validation/trigger parsing, and `procgroup` uses `cmd.Cancel`/`cmd.WaitDelay` plus residual process-group cleanup.

### Fixed

- **LLM connection pooling, redirect safety, and gate retry fairness**: `llm.NewClient` now clones and tunes `http.Transport` (128 idle connections, 32 per host, 90s idle timeout) and stops cross-host redirects before custom auth headers can leak. `Gate.Acquire` waits for cooldown/RPM windows before taking a concurrency slot (with RPM jitter), and `Client` re-acquires the gate on every retry attempt so 429/5xx backoff no longer holds the concurrency semaphore.
- **Report session loading security, caching, and OOM guards**: `report.LoadSessions` rejects absolute paths, `..` traversal, and symlinked session paths, and the CLI reuses it instead of a duplicate loader. `Summary` caches parsed session records across report renders and comparison refreshes; Markdown reports escape HTML, Markdown links/images, and @mentions, while HTML payloads cap inline inputs, finals, turns, tool calls, diffs, and score text with explicit truncation notices.
- **Report security and large-run performance**: Generated HTML reports now ship an offline Content-Security-Policy (`connect-src 'none'`, `object-src 'none'`, `base-uri 'none'`, inline script/style only, `data:`/`blob:` media) and CSV exports neutralize spreadsheet formula injection on non-numeric values. Chart style generation validates selector keys and color values against strict whitelists, embedded payload JSON parses natively without pre-processing `<\/` escapes, keyword filtering is debounced (150 ms), and the Cases consistency table paginates at 100 cases per page while displaying cache hit/savings metadata when `total.cache` is present in `summary.json`.
- **Deterministic directory tree hashing**: Added `util.TreeHash` using POSIX relative paths, executable-bit-only mode (`mode&0111 != 0`), and file content SHA-256 for cross-OS stability. Skill directory hashing in `config.computeHash()` now reuses `sandbox.SkipSkillEntry`, so changes under `tests/`, `evals/`, dot directories, `__pycache__/`, and `*_test.*` no longer change the config hash.
- **Concurrent-safe atomic writes**: `util.WriteFileAtomic` and `session.PayloadStore.Put` now use unique temporary files created with `os.CreateTemp(dir, ".tmp-*")` before rename, eliminating high-concurrency write races.
- **Replay side effects and clean workspace restore**: `--replay` no longer installs Skills or starts MCP servers, materializes the recorded session into the current run directory, and restores the latest workspace tree into a clean empty workspace. `session.Workspace.Restore` clears the destination first so files deleted by the subject do not leak back from the current fixture. Replay now shares the same materialization and Stage 2 scoring path as cache hits.

### Changed

- **Public interface slimming (CLI, environment variables, YAML schemas)**: Renamed the primary CLI command from `eval` to `run` with no hidden alias (`agore-eval run eval.yaml`; the `agore eval <args>` wrapper dispatches to `agore-eval <args>`), removed the duplicate `eval ci` mount so `ci` exists only at top level, and updated all workflows, scripts, examples, docs, demo tapes, and report sample generation. Consolidated the shared `ci` options (`--repo`, `--sha`, `--event-path`, `--token-env`, `--api-url`, `--details-url`) onto `ci` persistent flags with one `ci.ResolveContext` path and one default GitHub Actions details URL helper; deleted legacy `--no-cache`, `ci comment --max-failures`, `ci gate --pr` (and its PR lookup request), `ci gate`/`ci comment --runs-dir`, and plaintext `--token` on `ci trigger`/`ci check`; unified `--check-name` and the `Agore Eval` default, made warning-only policy violations return `neutral` from `ci check`, accepted positional `[run|summary.json]` on `ci check`, switched `ci trigger` and `cache stats` to `--format text|json`, made `md` the canonical Markdown format, added `-o` to `ci comment --output`, standardized `GITHUB_OUTPUT` keys to `run_id`/`run_dir`, and forwarded `run --offline` to dataset loading. Removed the undocumented `AGORE_EVAL_CI_*` variables and residual `AGORE_EVAL_MODEL_API_KEY_ENV`/proxy key-environment shielding, shared provider API-key fallback resolution between subjects and judges, and aligned model request limits: `params.max_tokens` is decoupled from `limits.output` (with a safe Anthropic fallback) and honored by `llm_judge`.
- **Schema regrouping and semantic disambiguation**: Restored `gate.yaml` to `check: { name }` + flat `rules` and removed its isolated integer `version` field (all YAML files now rely on strict `KnownFields(true)` without schema version numbers). Grouped agent workspace-tree settings under `workspace_tree` (`{enabled, max_entries}`, with scalar boolean shorthand). Grouped model transport resilience into `transport` (`timeout_s` default `120`, `retry`, `rate_limit`), kept it wired through `llm.Client`, direct/builtin drivers, and `llmproxy.Target`, and excluded the whole block from rollout cache keys. Added MCP cross-field validation (`headers` only with `url`, `env` only with `command`).
- **Benchmark data skeleton and fixes**: Replaced the overloaded `data`/`cases` layout with a strict `data` contract: `hf` or `path` (mutually exclusive), `select.limit`, and declarative `map` (top-level `cases` is static-only and forbidden with `data`). Fixed template rendering for `system`, `tags`, and nested map/slice values; made local `data.path` honor `limit`; included local data files in `benchmark.lock.json` drift checks; corrected the config-hash key for benchmark files. Added Beta status notices to both READMEs.

#### Migration table

| Type | Before | After |
|---|---|---|
| CLI | `agore-eval eval <eval.yaml>` / `agore eval eval <eval.yaml>` | `agore-eval run <eval.yaml>` / `agore eval run <eval.yaml>` (no `eval` alias) |
| CLI | `agore-eval eval ci ...` | `agore-eval ci ...` (`agore eval ci ...` wrapper remains valid) |
| CLI | `eval --no-cache` | `run --cache=off` |
| CLI | `ci gate/comment --runs-dir <dir>` | global `--out <dir>` |
| CLI | `ci gate --pr` | removed; `--pr` exists only on `ci comment` |
| CLI | `ci comment --max-failures` | removed (never consumed) |
| CLI | `ci trigger/check --token <value>` | remove the flag; use `--token-env <VAR>` (default `GITHUB_TOKEN`, `GH_TOKEN` fallback) |
| CLI | `ci trigger --event`, `--run-url`, `--api-base` | persistent `ci --event-path`, `--details-url`, `--api-url` |
| CLI | `ci check --name`, `--summary <path>` | `--check-name`; positional `[run\|summary.json]` |
| CLI | `ci trigger --json`, `cache stats --json` | `--format json` (default `text`) |
| CLI | `report/inspect --format markdown` | canonical `--format md` (`markdown` alias still accepted) |
| CLI | `--github-output` keys `run-id`, `run-dir` | `run_id`, `run_dir` |
| Environment | `AGORE_EVAL_CI_REPO`, `AGORE_EVAL_CI_SHA`, `AGORE_EVAL_CI_PR`, `AGORE_EVAL_CI_RUN_URL`, `AGORE_EVAL_CI_TOKEN` | removed; use standard `GITHUB_*` variables or `ci` flags |
| Environment | `AGORE_EVAL_MODEL_API_KEY_ENV` injected into agent processes | removed; use `model.api_key_env` in config and `.Model.APIKeyEnv` in templates |
| YAML (`eval.yaml`) | `init` template `version: "1"` | omitted; `version` remains optional free-form metadata |
| YAML (`benchmark.yaml`) | `data.source: file\|huggingface`, `data.repo/config/split/limit` + top-level `cases` templates | `data.hf: {repo, config, split}` or `data.path`; `data.select.limit`; `data.map` (rows never use top-level `cases`) |
| YAML (`benchmark.yaml`) | `file_exists`, `file_contains`, `file_equals` | `file` with `path` plus optional `contains`, `equals`, `regex` |
| YAML (`agent.yaml`) | `temperature` | `model.params.temperature` |
| YAML (`agent.yaml`) | `include_workspace_tree` + `workspace_tree_max_entries` | `workspace_tree: {enabled, max_entries}` or scalar `workspace_tree: false` |
| YAML (`model.yaml`) | `timeout_s` / `request_timeout_s`, `retry`, `rate_limit` at top level | `transport: {timeout_s, retry, rate_limit}` (default `transport.timeout_s: 120`) |
| YAML (`model.yaml`) | `limits.output` as an implicit `max_tokens` cap | `params.max_tokens` (when `0`, OpenAI/Google omit it and Anthropic uses `min(limits.output, 4096)` / `4096`) |
| YAML (`mcp.yaml`) | `transport` field | removed; inferred from `command` vs `url`; `headers` only with `url`, `env` only with `command` |
| YAML (`gate.yaml`) | `version: 1` and `comparisons` block | no schema `version`; `check: {name}` + flat `rules` using `delta_pass_rate`, `delta_mean_score`, `delta_cost_usd`, `delta_latency_ms` |

## [0.4.1] - 2026-12-30

### Added

- **Builtin workspace tree injection**: After sandbox preparation and Skill installation, the `builtin` driver scans the workspace and appends a compact lexicographically sorted relative path tree (`Workspace files (<N> files, <M> directories):`, directories ending with `/`) to the System Prompt before the first model turn. Hidden paths (`.git/`, `.agore-eval/`, `.agore-skill/`, `.venv/`), tool/eval metadata (`node_modules/`, `__pycache__/`, `evals/`, `tests/`, `*_test.*`), and the installed Skill directory are filtered out. Agent fields `include_workspace_tree` (default `true`) and `workspace_tree_max_entries` (default `200`, overflow truncated as `... (N more entries truncated)`) control the block.
- **`--max-steps` CLI override**: `agore-eval eval --max-steps <n>` overrides `limits.max_steps` for every `builtin` agent when `n > 0`, without mutating the loaded config or affecting explicit `eval.yaml` values when omitted.

### Changed

- **Builtin `max_steps` default and diagnostics**: The `builtin` driver default `limits.max_steps` is now `20` (explicit `eval.yaml` values still take precedence; `cli` agents remain unlimited by default). Stopping at the cap now reports `agent max_steps exceeded: steps=<n> max_steps=<limit> last_tool=<name|none>` in result errors, session error records, and LLM Proxy responses.

## [0.4.0] - 2026-12-29

### Added

- **On-demand CI triggers (`ci trigger`)**: Resolves `issue_comment` commands (`/eval`, ignoring fenced code blocks and quote lines), `pull_request` / `pull_request_target` labels, and `workflow_dispatch` inputs into `should_run`, `trigger_source`, `pr_number`, `head_sha`, `head_ref`, `args`, `actor`, and `reason` outputs. Authorization defaults to `OWNER,MEMBER,COLLABORATOR` and rejects `CONTRIBUTOR`, `FIRST_TIME_CONTRIBUTOR`, `FIRST_TIMER`, `MANNEQUIN`, and `NONE` without failing the job. Authorized comments receive a best-effort `eyes` reaction, and closed pull requests resolve to `should_run=false`. Supports `--json`, `--dry-run`, and `--github-output`.
- **Native GitHub Check Runs (`ci check`)**: Creates or patches Check Runs across `queued`, `in_progress`, and `completed` states with `--summary` (reusing the existing Markdown summary, Skill Lift table, and Case Matrix rendering), optional `--policy` gate evaluation, explicit `--conclusion` fallbacks for cancellation or infrastructure failures, compact headline titles, UTF-8 safe 65535-byte truncation for `output.summary` and `output.text`, `--github-output`, and `--dry-run`.
- **On-demand workflow guide and template**: English and Chinese documentation add the “On-Demand CI Evaluation & GitHub Checks / 按需 CI 评测与 GitHub Checks” guide with a copy-paste `.github/workflows/eval-on-demand.yml` using `agore-dev/setup-agore@v0`, `agore eval ci trigger`, `agore eval ci check`, and `agore eval ci comment`, plus permission and fork-safety guidance. `examples/github-actions/eval-on-demand.yml` ships the same template. Existing `ci gate`, `ci comment`, and `agore eval ci ...` alias paths remain backward compatible.

## [0.3.1] - 2026-12-29

### Fixed

- **Skill snapshot and installation isolation**: The Turn 0 workspace baseline is captured after `sandbox.InstallSkill`, so installed skill files no longer appear as agent-created workspace changes in diffs, reports, judges, or graders. `InstallSkill` now filters dotfiles/dot directories, `evals/`, `tests/`, `__pycache__/`, and `*_test.*` files to prevent evaluation assets from leaking into the subject sandbox.
- **Builtin `load_skill` schema and L1 guidance**: `load_skill` now declares an explicit `{"type":"object","properties":{}}` parameter schema, and the L1 disclosure prompt states both the positive trigger (call `load_skill` first when the task matches the skill description) and the negative counterexample (do not call it for unrelated tasks such as pure code bugfixes).

### Added

- **AAIF L1 progressive disclosure in `builtin`**: When a Skill is mounted, the `builtin` driver reads `SKILL.md` (or `skill.md`) frontmatter `name` and `description` (falling back to the directory name) and appends a concise L1 disclosure block to the System Prompt that tells the model to call `load_skill` only when the task clearly matches, otherwise complete the request directly. `load_skill` now names the skill in its description and returns the full `SKILL.md` plus workspace-relative L3 reference paths under `references/` (with a `read_file` hint). Results without a Skill keep the original System Prompt and tool list unchanged, and `gen_ai.skill.name` activation events plus tool trajectories remain intact.
- **Native A/B lift comparisons and `summary.json` schema**: `summary.json` now declares `schema: "agore-eval.summary/v1"` and auto-pairs `skill=none` (or empty) baseline Cells with `skill=<name>` candidates sharing `(agent, model, mcp)` into `comparisons` carrying pass-rate, mean-score, cost, and latency baselines, candidates, and deltas plus optional `skill_activation_rate` derived from candidate session trajectories (`load_skill` calls or `gen_ai.skill.name` records). Markdown reports and PR comments render a `## Skill Lift (vs Baseline)` table when comparisons exist.
- **Relative CI gates**: `gate.yaml` gains optional `comparisons` thresholds (`min_delta_pass_rate`, `min_delta_mean_score`, `max_delta_cost_usd`, `max_delta_latency_ms`) and `delta_pass_rate` / `delta_mean_score` / `delta_cost_usd` / `delta_latency_ms` rule metrics with optional `skill` selection. Existing policies remain compatible when these fields are omitted.

## [0.2.1] - 2026-12-29

### Added

- **Serial pacing, shared 429 cooldown, and model-level retry**: `eval.yaml` top-level `concurrency` pins default parallelism (with explicit `--concurrency` taking precedence); `Model.rate_limit.min_interval_ms` enforces shared per-endpoint request pacing; `Gate.Cooldown` advances the shared endpoint cooldown before retry backoff on HTTP 429; `Model.retry` (`max_attempts`, `base_delay_ms`, `max_delay_ms`) overrides retry behavior for subject models and named `llm_judge` models; the runner pre-registers rate-limit gates in `prepare()` so subjects and judges always share one gate.

## [0.2.0] - 2026-12-29

### Added

- **GLM / low-cost model resilience**: `internal/llm` and `internal/planes/llmproxy` retry HTTP 429/502/503/504 and transient transport errors with exponential backoff, jitter, `Retry-After` support, and context cancellation; `Model.rate_limit` isolates per-endpoint concurrency and RPM quotas across subjects and judges; `Model.timeout_s` overrides the default 120s client timeout; `params.extra` passes provider-specific top-level fields such as GLM `thinking`; `reasoning_content` is parsed from OpenAI-compatible replies and SSE streams and recorded in sessions.
- **Workspace-aware and resilient `llm_judge`**: `args.model` and `args.models` resolve `eval.yaml` model keys first, judges default to `temperature: 0`, tolerant JSON parsing extracts balanced objects from prose-wrapped replies with one correction retry, and `include_diff` / `include_files` inject bounded workspace changes and matching file contents into the judge prompt.
- **CI flags on the Go CLI**: `agore-eval eval` and `agore-eval report` accept `--github-step-summary` and `--github-output`; GitHub Actions examples use `agore-dev/setup-agore@v0` with `agore eval`, and the unreleased `action.yml` / `action/` TypeScript Action and its workflow checks are removed.

- **shadcn + shadcn charts single-page analysis report (`web/report/`)**: Adds a React 19 + TypeScript + Vite + Tailwind v4 + shadcn/ui (Base UI) + Recharts 3 single-file offline report application that reuses the ecosystem brand tokens and light/dark themes. The app uses a multi-view architecture with a compact desktop sidebar and mobile navigation drawer (Overview / Dimensions / Cases / Failures / Results); the top bar keeps only breadcrumbs and actions, and run descriptions and metadata are consolidated into an expandable Run card on Overview. View and drill-down state is written to the URL hash with browser Back/Forward support. A built-in Dimension Explorer ranks by agent/model/skill/mcp/benchmark/tag/scorer and drills down from Run → dimension group → Cell/Case → Trial evidence drawer (Benchmark uses structured filtering; omitted/empty/`none` Skill/MCP values are treated uniformly; drawer navigation scope is derived deterministically from the URL, so deep links, reloads, and Back/Forward all restore correctly; empty-dimension deep links do not silently switch dimensions; repeated clicks on the active view do not push duplicate history entries; drilling down from a Cases matrix tile preserves the full matrix and opens the corresponding Trial list panel); global cross-filtering (status/Cell/dimension/tag/trial/scorer/keyword/score range), KPI overview, Cell comparison, score distribution, scorer breakdown, failure root-cause aggregation, Case × Cell heatmap, sortable paginated results table, and a Case Detail drawer with multi-Trial switching and keyboard navigation (Input/Final/Answer, Scores rationale/evidence, Turns, Tools, line-level Workspace Diff, and Raw JSON). `agore-eval eval` and `agore-eval report --format html` output this SPA by default (`./dx report-web-build` syncs build artifacts and source SHA-256 to `internal/report/template.html`; `./dx check` automatically verifies frontend/backend artifacts do not drift, and clean checkouts still compile with zero Node dependency), while keeping the `#report-data` JSON contract and `</` escaping fully compatible. It also provides `agore-eval report --format html --template <file>` custom template rendering (`report.HTMLWithTemplate`), an in-place upgrade script for existing `report.html` files, and `./dx report-web-*` engineering commands. Fixes single-snapshot sessions (such as errors after Turn 0) falsely reporting unmodified initial files as added; workspace change rollback records now read actual blob content.

### Changed (agore-eval major refactor)

- **Clean-break single-file config schema**: Top-level `name`, `version`, `description`, `trials`, `agents`, `models`, `skills`, `mcps`, `benchmark`, `base`, and `matrix`; definitions support inline mappings or relative path references, removing `apiVersion`/`kind`/`metadata`, the `definitions` wrapper, `providers`, and standalone Skill wrappers. `mock` models use `script` (`tool`/`args` or `text`). YAML parsing records a real `Locations` line index.
- **`init` now generates a single minimal `eval.yaml`**: Inline `builtin` Agent, `mock` model, and Benchmark; works with zero keys through `inspect` → `eval` → `report`.
- **Unified `internal/llm`**: Removes ADK, OpenAI SDK, Anthropic SDK, GenAI SDK, and their transitive dependencies; pure `net/http` implementation of OpenAI-compatible, Anthropic Messages, Google Gemini (custom `BaseURL` supported), and the sole Mock backend; `builtin` becomes a native ReAct driver with 4 built-in tools and a live limiter enforcing `max_steps`/`max_usd`.
- **Charm v2 terminal and offline HTML report**: Removes the heavy full-screen TUI, glamour, charmbracelet/log, termenv, nerdfont, and hand-written components; `eval` uses non-fullscreen inline Bubbletea v2 + bubbles spinner/progress + lipgloss/v2 table; `inspect` uses Charm v2 panel/table/tree; `eval` automatically generates a single-file offline interactive `report.html` (metric cards, matrix, status/Cell/tag/keyword filters, case details, tool calls, scoring rationale, and workspace file diff), and `report --format html` outputs the same report.
- **`inspect` SARIF 2.1.0 contract**: Outputs real YAML line numbers (`startLine >= 1`), relative POSIX URIs, rules sorted by `id` with exact `ruleIndex`, `message.text`, and fingerprints; text format shows API Key, models.dev cache, and lock status.
- **`benchmark sync` convergence**: Removes `benchref` and `syncbench` and merges them into lean `benchlock`; verifies only local files and HuggingFace row SHA-256 and writes `benchmark.lock.json` with `--apply`; no longer fetches raw GitHub files, enforces semver, or rewrites YAML version numbers.
- **`ci` convergence**: Environment detection keeps only GitHub Actions and local mode; removes secondary `gate.yaml` YAML AST parsing and annotations pointing at `gate.yaml`; ratio thresholds uniformly use `[0,1]` (or explicit percentage strings); PR comments reuse the `internal/report` Markdown summary; `pass@k`/`pass^k` in `internal/report` group by `(Cell, Case)` and use consistent unbiased combinatorial formulas.
- **Core deduplication**: Removes `agentruntime`, `agentsession`, session `state.go`, the `mcptest` production package, dead sandbox functions, and multiple duplicate utility helpers; unifies `writeJSON`/`NewID`, `capBuffer`, env/template rendering, and model resolution entrypoints; the `models.dev` cache writes raw JSON directly to disk.
- Updates all `examples/`, READMEs, and English and Chinese documentation bodies to the new config, CLI, and HTML report; removes `<TuiKeymap>` references.

### Fixed (agore-eval B1–B13)

- **B1** The data race from concurrent workers writing shared `CaseSpec.Turns` and duplicate prompt concatenation are fixed with pre-execution value copies.
- **B2** LLM Proxy deduplicates `tool_call_id` per session to avoid writing duplicate historical messages into `tool.result`.
- **B3** Gemini requests no longer inject a top-level `model` and uniformly use paths with the `/llm/<id>` prefix stripped.
- **B4** `llm_judge` cost is recorded separately as `judge_cost_usd` and no longer mistakenly triggers agent `max_usd`.
- **B5** Fixes silent truncation of large `maxTokens` configs.
- **B6** `pass@k`/`pass^k` group by `(Cell, Case)` with a unified combinatorial formula.
- **B7** Removes the broken Legacy SSE handshake from MCP Gateway, keeping only Streamable HTTP POST and stdio backends.
- **B8** MCP Gateway caches `initialize` results to avoid repeated `initialize` on the same stdio backend.
- **B9** The `llm_judge` prompt serializes all turns.
- **B10** `exact`/`contains` explicitly check expected presence and type and error directly when missing.
- **B11** Session is split into read-only `Read` and writing `Create`/`OpenWriter`, per-event `fsync` is removed, and buffered writes flush on read or close.
- **B12** Subprocesses uniformly use `procgroup` and a single `procgroup.Buffer`; the command grader, CLI, setup, and builtin shell properly distinguish timeout from cancellation; the SSE capture buffer is limited to `maxBodyBytes`.
- **B13** `builtin` and unified `internal/llm` correctly use Google `BaseURL` and enforce real-time circuit breaking for `max_steps`/`max_usd`.

### Changed

- The docs site restructures around three bilingual feature pages—Evaluate (`/[lang]/evaluate`), Recording (`/[lang]/recording`), and Quickstart (`/[lang]/quickstart`)—with a shared four-item top nav (Evaluate, Recording, Quickstart, Reference), synchronized landing-page links, and one charcoal evidence window per section (tabbed code windows carry a copy button). The `/docs` tree slims from 20 pages to an overview plus 6 CLI/config references, absorbing the quickstart, concepts, guides, and examples-and-glossary content; the 4 contributing pages move back into the repository under `docs/dev/` and are indexed from `CONTRIBUTING.md`, while every removed route gets a 301 in `docs/public/_redirects`. The sitemap, Markdown mirrors for the new feature pages, and all internal links are updated accordingly.

- The three feature pages go visual-first with final short copy: the evaluate hero leads with a sample `agore-eval report` comparison table (periwinkle lift rows), the config section pairs a compact benchmark.yaml + eval.yaml relation bar with a three-tab Shiki window of the real repository examples (including `examples/mcp/benchmark.yaml`), the matrix section renders a live base + matrix YAML beside a 2×2 expansion card, and the scoring section shows a single-case grading canvas (trajectory / file+contains / llm_judge rows with a pass@3 footer). The recording page adds a millisecond session-trace timeline card next to the black-box boundary diagram and upgrades report exports to a four-tab preview window (`#format-md` / `#format-html` / `#format-json` / `#format-junit`) built from the real Markdown, summary.json, and JUnit outputs, while the quickstart compresses every walkthrough step to a single line. The grading canvas keeps scorer badges on one line (`whitespace-nowrap` with a wider scorer column), and the session trace stacks full-width below the boundary diagram so every timeline row stays unsplit.

- The docs site renames the top-nav, footer, and sidebar docs entry to 参考 / Reference (the `/[lang]/docs` route is unchanged), removes the tinted background boxes behind card icons site-wide in favor of clean 18–20px periwinkle line icons, and rewrites the three feature pages around user benefits (evaluate: data-driven decisions; recording: trace-based debugging plus zero-cost re-grading; quickstart: offline report in a minute, then PR gates in three steps).

- The feature-page code and terminal windows render build-time Shiki highlighting (`github-dark-default` on the charcoal evidence surface, symmetric `px-6` padding, zero client highlighter), and every interactive tab group syncs URL `#hash` anchors both ways: quickstart install (`#install-homebrew`, `#install-archive`) and walkthrough (`#local`, `#dataset`, `#ci`), evaluate config (`#benchmark`, `#eval`), and the recording replay window. The quickstart CI stage now shows the complete real GitHub Actions integration—the `.agore/gate.yaml` policy, the read-only `eval.yml` workflow, and the `workflow_run`-triggered `eval-report.yml` gate/comment workflow—inside a three-tab window, with prose step titles instead of fake shell prompts. The always-charcoal windows keep their inline Shiki colors in the light site theme by scoping the docs `--shiki-dark` override to `.prose`, and the quickstart hero breaks at the comma on desktop instead of splitting a word.

- The docs site adopts the official Agore Registry brand assets (`agore-symbol`, `agore-symbol-dark`, `agore-eval-lockup`, `agore-eval-lockup-dark`, and the canonical app icon), replacing inline text mockups and the old standalone icon across the header, footer, docs navigation, hero watermark, ecosystem menu, and favicon. The landing page footer and docs sidebar now link back to the localized agore.dev site (`https://agore.dev/zh` and `https://agore.dev/en`), and compact header spacing keeps the lockup undistorted at 390px.

- The docs site adopts the Agore Product Neobrutalism visual pilot across the landing page and shared documentation foundations: clear square borders and controls, periwinkle as the EVAL accent with mint reserved for passing states, selective hard offset shadows, technical grid surfaces, mono section labels, square terminals and recording frames with visible captions, and restyled feature cards, tabs, buttons, code blocks, navigation, and footer without changing content.

- The docs site adopts the Agore Motion System: the landing flow reveals Benchmark and Evaluation inputs, ordered connectors, row-by-row matrix cells, and the report in sequence; the evidence boundary and its channel connections draw progressively with periwinkle accents; the live terminal sequences rows and derives its result bar from existing progress values; number tickers, tactile square cards and buttons, recording frames, and stable-size tabs respect reduced-motion final states, pause ambient loops offscreen, and reduce motion on mobile.

- The docs site completes WCAG 2.2 AA remediation: modal mobile navigation and docs sidebar focus containment with inert backgrounds, scroll lock, named dialog semantics, and focus return; pause/play controls with reduced-motion static posters for looping terminal GIFs; opaque 3:1 focus indicators on light and dark surfaces; named localized search, language, and page-action popovers; Chinese localization of Fumadocs UI chrome and language-of-parts attributes; improved text contrast for terminal titles, captions, eyebrows, diagram labels, tinted mobile cards, and dark syntax comments; keyboard-focusable code scroll regions; and deliberate alternating light, tinted, and dark landing surfaces.

- Docs English tree is brought to full parity with the Chinese source: the `version` command in the CLI reference gains its command block, the result-status precedence list in Drivers & scorers gets its lead-in sentence, the `command` scorer section in Scorers & metrics gains the missing cross-reference to the grader protocol, and the `inspect` command-overview row says "environment" instead of "models" to match the zh source.

- Docs zh extending guide aligns the driver walkthrough lead-in with its three subsections: it now says "three steps" and groups the enumerated work as implementing the `Driver` interface, registering the factory and allowlisting the driver, then end-to-end verification with unit tests.

- Docs zh quickstart aligns the tinyMMLU sample summaries with the real measured run recorded in `examples/tiny-mmlu`: the full-run block now shows the actual 93.0% pass rate (93 passed / 7 failed) and the measured `$0.0324` off-peak cost instead of the invented 81% / `$0.0084` figures, and both Terminal blocks adopt the real summary-table shape (Cell-label first column, 0-100 mean score, `ms`-suffixed latency, `run_`-prefixed run directory, `next:` hints, and the real `✓`/`✗` status-line marks).

- Docs en quickstart mirrors the same tinyMMLU sample fix so both locales stay byte-identical in their Terminal output blocks: the smoke and full-run summaries now show the real measured run from `examples/tiny-mmlu` (93.0% pass rate, `$0.0324` off-peak cost, real table shape and status marks), replacing the old 81% / `$0.0084` samples.

- Docs quickstart drops the API key entry step: the second section retitles to "Prepare the tinyMMLU example", the `read -rs`/`read -rsp` block that wrote and exported `DEEPSEEK_API_KEY` plus the no-echo/no-history wording are removed, an info Callout before the smoke-test step now states that the evaluation commands expect the variable to be set in advance (obtaining and exporting the key is left to the reader), and the 401 troubleshooting row now says to confirm the variable is set and valid; applied identically to zh and en.

- Docs quickstart embeds a real HTML report demo: a real run of the zero-key mock example (`init`, then `eval --trials 3`) produces a self-contained `report.html` published with the docs site at `/docs/demo-report.html`, and the bilingual quickstart gains a prominent "view the demo report" link where it introduces the HTML report; adds five real screenshots (metric-card Overview, Case × Cell matrix, multi-dimensional filtering, case detail drawer, and the Scores rationale tab) under `docs/public/docs/report/` at 2880×1800.

- Docs terminal snapshots tighten windows to fit content: `demo/docs/split.py` supports per-segment `# @height`/`# @width` overrides of the master tape geometry, and the four workflow GIFs shrink from a shared 860×940 to init 300 / inspect 810 / eval 340 / report 640; the report segment clears the screen after the Markdown summary before running the HTML export so the settled frame stays complete; the GIF width/height attributes embedded in quickstart are corrected to match (tiny-inspect fixed to 920×720).

- The docs site English tree expands from placeholder pages to a complete English version: all 48 body pages across the user and contributor trees are translated against the Chinese source, terminology follows the English glossary, and frontmatter, Mermaid diagrams, and code block comments are synchronized into English.

- Docs terminal snapshots are recorded once and then split by command: a new self-contained master tape `demo/docs/workflow.tape` (init → inspect → eval → report, mock model, zero keys) is split by `# @segment` markers into one segment per command in `demo/docs/split.py`, and each segment replays prerequisite commands off-screen before recording from a clean prompt. Each command step in the `first-eval` tutorial embeds the corresponding segment, and the static screenshot in the "Replay historical reports" section is replaced by a real `report latest` recording. The old `first-*` tapes are retired. Recording artifacts keep only GIFs for their consumption contexts, with unreferenced MP4s no longer stored redundantly.

- The Cloudflare Pages `_redirects` default redirect at the docs site root changes to `/en`, and the meta refresh fallback page for non-Cloudflare environments points to the English version as well.

- User and contributor documentation is rewritten end-to-end across the four Diátaxis quadrants: tutorials add observation anchors for every step, how-to guides become goal-driven numbered steps, reference field tables unify on "Field / Type and values / Required and default / Description and constraints", and explanation pages argue around design tensions.
- How-to guide titles are unified as "How to ..." forms; field listings in steps are reduced to minimal necessary configuration, and complete field tables route to reference pages.
- Landing-page copy is rewritten, statistics change to 4 composable dimensions and 6 built-in scorers, and semicolons and dashes are cleaned out of site copy.
- The docs site adopts the ecosystem unified brand theme: periwinkle accent, synthesized brand logo, night hero card, and ecosystem links footer; landing-page copy is polished again for bilingual tone.
- Docs site heading fonts switch to the Noto Serif serif stack, matching the typography of the three ecosystem sites.
- The landing-page hero adopts the ecosystem unified live-terminal theme: an oversized wordmark on the left, the hero recording GIF replaced by a looping CSS terminal panel, and output morphology taken from a real TUI run.
- The landing-page hero becomes full-bleed; navigation is unified as "User Docs / Contributor Docs / Ecosystem"; the ecosystem menu becomes a dropdown with project theme colors and blurbs; the brand mark becomes inline SVG plus text rendering; and the footer is reduced to a single-line concise layout.
- The landing-page hero is a permanent night banner; sections below the hero follow the site light/dark theme, with new hairline dividers, theme-colored eyebrow labels, and serif display numerals; card colors switch with theme.
- The docs site directory moves from `website/` to `docs/`, matching Cloudflare Pages' root directory setting. Build commands, CI, and documentation references are synchronized.

### Fixed

- `TuiKeymap` and `ApiKeySetup` components render copy according to page language; English documentation pages no longer contain hard-coded Chinese.
- User documentation adds descriptions of the `contains` scorer and the `agore-eval completion` command, and fixes the `benchmark sync` drift error and the session recording interface description in `add-driver`.
- The `first-eval` tutorial completes the relationship between `eval.yaml`, `agent-builtin.yaml`, `model-mock.yaml`, and `benchmark.yaml`, explaining the source of the `100.0%` pass rate.
- Reference page field types, defaults, and validation constraints are verified item by item against `internal/config`, `internal/cli`, `internal/graders`, and `internal/report`.
- Old documentation redirects on the docs site are narrowed to `/docs/user/*` and `/docs/contributor/*`, no longer hijacking static assets such as `/docs/terminal/*`, `/docs/diagrams/*`, and `/docs/*.png`. The build adds validation asserting `/docs/` resources referenced by content exist and are not matched by `_redirects` rules.
- The docs site fumadocs upgrades to core 16.19.10 / mdx 15.6.5, fixing a version mismatch that caused `meta.json.js` evaluation failure and interrupted production builds.

## [0.1.0] - 2026-12-05

### Added

- Four-axis evaluation model: `agent`, `model`, `skill`, and `mcp` expand by Cartesian product into `Cell`s. An Evaluation uses `base` for fixed axes, `matrix` for variable axes, and `trials` controls the repetition count per case.
- Five definition entities: `Evaluation`, `Benchmark`, `Agent`, `Model`, and `MCP`. A Skill points directly to a directory containing `SKILL.md`.
- Benchmark contract: `data` supports local JSONL and HuggingFace datasets-server; `cases` supports single-turn `input` and multi-turn `turns`, and provides `workspace`, `setup`, `expected`, `trajectory`, and `tags`. Dataset rows expand into cases through `{{ .Row }}` and `{{ .RowIndex }}`.
- Answer extraction and input templates: `prompt` is concatenated before the first-turn input; `answer.extract` supports `boxed`, `answer_line`, `last_integer`, `choice`, and `regex`; commands, environment variables, and scorer arguments share the template context.
- Model definition: supports OpenAI, Anthropic, and Google protocols; gateway fields `protocol`, `base_url`, `api_key_env`, and `headers` live directly in `kind: Model` and can be completed through `models.dev` references. `params`, `cost`, and `limits` cover sampling, pricing, and window configuration.
- `builtin` Agent driver: built-in Agent loop, `read_file`, `write_file`, `list_dir`, and `shell` tools, Skill installation, and MCP Server tools can be registered directly as builtin tools.
- `cli` Agent driver: runs an external command-line Agent as a subprocess, supports single-turn and multi-turn, and renders commands and environment variables per turn.
- Transparent LLM Proxy: intercepts OpenAI, Anthropic, and Google requests from `cli` Agents, records requests, responses, tool calls, and token usage, detects Skill activation, and enforces live `max_steps` and `max_usd` circuit breakers.
- LLM Proxy's `mock` model supports OpenAI, Anthropic, and Google protocols and generates protocol-shaped streaming SSE.
- Model axis `protocol: mock` supports zero-key evaluation: no Agent loop runs; it records tool steps from the `mock:` script and takes the last `final`.
- Unified MCP Gateway: hosts stdio and HTTP MCP Servers, exposes a local standard HTTP MCP endpoint, keeps stdio processes alive across turns, and records `mcp:<server>/<tool>` calls and results.
- MCP tool name normalization: `mcp__<server>__<tool>`, `<server>__<tool>`, and `mcp.<server>.<tool>` uniformly match Gateway bare tool names to avoid duplicate records.
- Six core Scorers: `exact`, `regex`, `file`, `trajectory`, `llm_judge`, and `command`. `file` unifies file existence, contains, equals, and regex checks; `contains`, `file_exists`, `file_contains`, and `file_equals` remain compatibility aliases.
- Scorer custom `id`; `scorer.<id>` can appear as a first-class metric in reports and `ci gate`.
- `trajectory` matching: parameters default to subset matching and support `$contains:`, `$regex:`, `forbidden`, and MCP tool name matching.
- `command` Scorer: receives trajectory and usage, supports a zero-JSON exit-code mode, and treats non-zero exit as fail rather than framework error.
- `llm_judge` supports selecting OpenAI, Anthropic, and Google protocol models through `args.model` or `args.models`.
- Metrics: `pass_rate`, `pass@k`, `pass^k`, `mean_score`, `cost_usd`, `latency_ms`, `error_rate`, and `scorer.<id>`.
- Presentation is unified on a 100-point scale: `mean_score` and Scorer means display from `0.0` to `100.0`, and ratios display as percentages. JSON and internal storage keep `[0,1]`.
- `ci gate` supports `cell` filtering, `pass@k`, `pass^k`, and `scorer.<id>`, and score thresholds accept both `[0,1]` and 100-point forms. `ci comment` creates or updates PR comments by marker. `ci` detects GitHub Actions, GitLab CI, Jenkins, CircleCI, Buildkite, Azure Pipelines, Travis CI, and local environments from environment variables.
- `inspect` command: read-only checks with environment and validation output, supporting text, JSON (`inspect/v1`), Markdown, and SARIF 2.1.0, with `--strict`, `--offline`, and `--verbose`.
- `init` command: generates a directly runnable builtin Agent and scripted model evaluation including one `list_dir` tool call, with no API Key required.
- CLI command set: `init`, `inspect`, `eval`, `report`, `ci gate`, `ci comment`, `benchmark sync`, `models show`, `models refresh`, `completion`, and `version`.
- `eval` flags: `--concurrency`, `--trials`, `--filter`, `--limit`, `--replay`, `--offline`, `--keep-workspace`, and `--quiet`.
- Report formats: Markdown, HTML, JSON, and JUnit. JSON preserves raw `[0,1]` values. Markdown output to stdout is a summary, while the file written with `-o` is the full report.
- Unified interactive TUI: `eval` and `report` share a report screen with Overview, Explorer, Failures, case details, and Cell details. It supports filtering, sorting, drill-down, and export, and the bottom-bar key hints change with the current page.
- Run artifacts: `run.json`, `results.jsonl`, `cases.json`, `sessions/`, `summary.json`, and `report.md`. Each case session writes to its own `sessions/<id>/` with `session.jsonl`, payload CAS, and workspace snapshots.
- Semantic Replay: `eval --replay <run>` re-scores using existing sessions without executing the subject, and restores the workspace from the latest workspace snapshot. `Session.StateAt(seq)` can reconstruct the conversation, tool calls, and workspace tree by sequence number.
- `benchmark.lock.json` and `benchmark sync`: pin dataset revisions, upstream scorers, and local graders, with offline checking, version validation, and sealing. The schema is `agore-eval.benchmark-lock/v1`.
- Examples: `tiny-mmlu`, `matharena-apex`, `data`, `model`, `skill`, `mcp`, `trajectory`, and `workspace`, 8 runnable Evaluations in total, plus `examples/github-actions` workflow templates.
- `examples/mcp`: a zero-key stdio MCP example demonstrating cross-turn calls, with state retention asserted by runner unit tests.
- Documentation site: built with Fumadocs, Chinese default, separate user and contributor docs organized by the four Diátaxis quadrants. The README and site provide VHS demos, and the home page autoplays the report clip.
- Docs site components: adds the Terminal terminal-output component; terminal output, file trees, steps, and side-by-side content use Terminal, Files, Steps, and Tabs components respectively.
- Docs snapshots: `./dx docs-snapshots` records tutorial terminal output with vhs; live eval screenshots and TUI screenshots are re-recorded alongside the progress-bar redesign.
- Contributor documentation records internal formats for the run directory, `session.jsonl`, payload CAS, workspace snapshots, and benchmark lock.
- Engineering entrypoint `./dx` and mise toolchain: atomic commands including `check`, `docs-build`, `release-check`, `demo`, `docs-snapshots`, and `diagrams`, wired into CI, goreleaser, OpenSSF Scorecard, and dependency update configuration.
- English-first `README.md` and Chinese `README.zh-CN.md`, both with centered badges and a language switcher at the top.

### Changed

- Execution paths are derived from axis combinations. When `skill` or `mcp` is not `none`, the Agent axis must be configured; a `builtin` Agent must have a model axis.
- Model gateway parameters are inlined into `kind: Model`; private gateways no longer need separate Provider files. `definitions.providers` and `kind: Provider` retain a read-only compatibility path, and public documentation describes internal gateway fields only.
- `definitions.skills` points directly to a directory containing `SKILL.md`. YAML wrapper files pointing at `kind: Skill` retain read-only compatibility.
- `driver.kind` becomes the recommended field; `builtin` and `cli` are the only two Agent drivers.
- Agent `limits.timeout_s` replaces `wall_clock_s`; `max_steps` and `max_usd` take effect at runtime.
- Case `setup` is executed once by the runner before the driver for `builtin`, `cli`, and direct `model`, subject to the Case timeout.
- The `inspect` matrix summary adds the `mcp` dimension; TUI dimension columns, filters, and Cell details add MCP in sync.
- On a TTY, `eval` uses the interactive TUI. On non-TTY or with `--quiet`, stdout stays silent while per-result progress and summaries are written as structured logs to stderr.
- On a TTY, `report` opens the interactive report screen by default. Pipes, `-o` files, and `html/json/junit` formats remain non-interactive.
- Example locks in `benchmark.lock.json` are tinyMMLU 1.0.2 and MathArena Apex 1.0.1; `examples/data` gains a local lock for its sealed `benchmark.yaml`.
- Model cost, tokens, and latency uniformly enter `usage`, and reports and the TUI use the same data.
- The docs site execution chain, metrics, scorers, definitions, and command structure switch to Mermaid diagrams that follow the site light/dark theme. Complex topologies and animated diagrams retain Excalidraw and SVG, and record types switch to tables.
- The docs site removes top navigation links, and the `/docs` root redirects to `/docs/user`.
- Examples migrate to the v2 schema: delete `provider-*.yaml` and `skill-pdf.yaml`, inline model gateway fields into `kind: Model`, and point `definitions.skills` directly at directories. `examples/skill` file checks migrate from `file_exists` to `file`.
- `./dx release-check` adds diagram rendering verification and fails when generated output differs from committed files.
- CLI, TUI, and report output switch to English; code comments are unified in English, docs site body text stays Chinese, and terminal snapshots and demo GIFs are re-recorded in sync.

### Fixed

- Fixes LLM Proxy triggering the circuit breaker after exactly reaching `max_steps` or `max_usd`: limits are checked only before a new request arrives, so finishing normally after reaching the cap is no longer misreported as over-limit.
- Fixes `cli` Agent not falling back to `driver.temperature` when `params.temperature` is unset.
- Fixes Model axis evaluation failing when only `mock` is configured, and builtin Agent not applying model parameters.
- Fixes LLM Proxy streaming `mock` SSE responses not being fully recorded.
- Fixes TUI rendering width overflowing the container when the column width budget is insufficient, which wrapped lines and crushed the sidebar.
- No longer switches automatically to Failures when the run has errors. Failures adds a REASON column showing the first error reason.
- At the end of the case detail Conversation, displays the full error message and the failing Scorer's rationale in red using answer styling.
- Narrow terminals hide the right sidebar to avoid squeezing the main content with the Logo and info panels.
- Fixes dark-terminal detection blocking reads at TUI startup and swallowing the first keypress. The Markdown theme is fixed to Tokyo Night and can be overridden with `GLAMOUR_STYLE`.
- Fixes the `eval` progress bar not refreshing, leaving a residual status bar after completion, and report summaries being drowned out by per-result details.
- Fixes the `eval` TUI progress bar being fixed at 24 characters and jumping directly to the target value: the live main area centers a spinner, spring-animated progress bar, percentage, and counts; on completion it shows 100% before switching to the report screen, and the report page no longer leaves a residual progress bar.
- Fixes custom `scorer.<id>` metrics showing as `-` in the HTML report totals row and CI comments.
- Fixes `scorer.<id>` totals being computed as unweighted means across evaluation cells; HTML, Markdown, CI comments, and `ci gate` uniformly aggregate over all non-skipped results.
- Fixes MCP tool calls and results not being attributed to the current turn.
- Fixes duplicate raw calls and Gateway records when the CLI reports namespaced tool names such as `mcp__<server>__<tool>`, which caused `exact` trajectory failures.
- Fixes `setup` lacking timeout, process-group cleanup, and output caps; timeouts or failures mark the result as `error`.
- Fixes the TUI Explorer missing the MCP column and MCP filter dimension.
- Fixes Markdown report tables using truncated labels instead of full Cell labels.
- Fixes incorrect `./dx eval` example arguments in the README that could not be executed directly.
- CI checkout pulls LFS assets to avoid missing large files when building docs.
- Skips code scanning uploads and OpenSSF Scorecard result publishing while the repository is private.

### Breaking

- Removes the `acp` Agent driver and builtin Docker sandbox. External Agents are integrated through the `cli` driver, with isolation left to the external container environment.
- Removes the `max_usd`, `max_steps`, and `max_latency` Scorers. Budgets and timeouts use `agent.limits` and CI metric rules instead.
- Removes `eval --replay-protocol`. Replay keeps only semantic replay; protocol-layer recording is no longer public.
- Removes the `show` and `validate` commands. Use system tools or an editor to inspect files, and `inspect` for config validation.
- Project is renamed to **Agore Eval**, the binary changes to `agore-eval`, the config version changes to `agore-eval/v2`, and the environment variable prefix changes to `AGORE_EVAL_`. The logo initials remain **AE**.
- Config supports only `agore-eval/v2`. v1 Suites must be rewritten as Evaluations.
- The run directory format does not promise backward compatibility. After upgrading, clear `runs/` and recreate.
