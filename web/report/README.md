# Agore Eval Report SPA (`@agore/report-web`)

A single-file, offline-first evaluation dashboard for `agore-eval` runs, built with **React 19 + TypeScript + Vite + Tailwind CSS v4 + shadcn/ui (Base UI, `base-nova`) + shadcn charts (Recharts 3)**.

It consumes the exact JSON payload produced by `internal/report/html.go` (`<script id="report-data" type="application/json">`) and renders a self-contained HTML file that works directly under `file://` with zero CDN or network requests.

---

## 1. Analysis of the legacy report & key design decisions

### Legacy information architecture (`internal/report/template.html`)

The original HTML report is a zero-dependency vanilla-JS page embedded via `go:embed`. Its structure is a single flat column:

1. Title + inline run metadata
2. Seven static KPI cards (`Results`, `Pass rate`, `Mean score`, `Cost`, `Latency`, `pass@k`, `pass^k`)
3. A Cell × metric summary table ("Matrix")
4. Status / Cell / tag / keyword filters above a flat results table
5. A bottom-of-page "Case Detail" panel rendering Input, Final, Answer, Scores, Turns, Tool Calls, and Workspace Diff

### Shortcomings identified

- **Weak analytical hierarchy**: KPIs, Cell comparisons, and per-case evidence have equal visual weight. Comparing models/agents requires reading raw table numbers across many columns.
- **No distribution or root-cause views**: users cannot see score spread, flaky cases (`pass@k` vs `pass^k`), scorer bottlenecks, or recurring error messages without reading every row.
- **Detached drill-down**: selecting a row renders details far below the fold, losing table context. Comparing Trial 1 vs Trial 2 of the same case requires scrolling back and forth.
- **Global vs filtered ambiguity**: filters only narrow the results table. KPI cards and the Cell table stay global, so users cannot ask "what is the pass rate and cost of `agent=solver` on `smoke` cases?"
- **Raw workspace diffs**: `before` and `after` blobs are stacked as plain red/green blocks without line numbers or a true line-level diff.

### Key design decisions

- **Default SPA with clean-checkout Go builds**: `./dx report-web-build` builds `web/report/dist/index.html` and syncs it into `internal/report/template.html` (a committed generated artifact, marked `linguist-generated`). As a result, `agore-eval eval` and `agore-eval report --format html` emit the SPA by default, while clean checkouts and Go-only CI still compile with `go:embed` and zero Node dependency. `report.HTMLWithTemplate(summary, tpl)` and `--template <file>` remain available for custom HTML shells, using the identical payload and `</` → `<\/` escaping.
- **Single-file offline artifact**: a custom Vite plugin inlines all JS, CSS, and Latin variable fonts (`Inter Variable`, `JetBrains Mono Variable`) into `dist/index.html`. No external scripts, stylesheets, or font requests. Filter state lives in React state and `location.hash` (never `BrowserRouter` or runtime `fetch` under `file://`).
- **Multi-view sidebar architecture**: a compact desktop sidebar (`w-56`) and mobile navigation drawer organize the report into five views — **Overview** (expandable Run info card, KPIs, Cell comparison, score distribution, scorer summary), **Dimensions** (multi-level explorer), **Cases** (Case × Cell matrix + expandable case consistency), **Failures** (root causes + non-passing trials), and **Results** (full sortable/paginated explorer). The top bar holds only navigation breadcrumbs and essential actions; view and drill-down state live in `location.hash` (`view`, `dim`, `group`, `dimcase`) with real history entries for Back/Forward.
- **Brand-aligned analytical UI**: reuses the Agore design tokens from `docs/styles/agore-tokens.css` (periwinkle accent `#5146b8` / `#8a8ff0`, mint `#68e0b4`, ink `#152d4f`, night `#0b1017`), light and dark themes, tabular numerals, semantic status colors, and no decorative gradients.
- **Multi-level dimension drill-down**: the **Dimensions** view ranks groups across `agent`, `model`, `skill`, `mcp`, `benchmark`, `tag` (multi-value), and `scorer` by pass rate, mean score, errors, cost, or latency. Selecting a group (`Run → model → nova-pro`) reveals its mini-KPIs, constituent Cells, and Cases; selecting a Case (`→ fix-addition`) lists every Trial across cells, opening the shared Case Detail evidence drawer. Breadcrumbs and Back buttons walk every level; empty axes (e.g. `#view=dimensions&dim=skill`), single-group axes, and filtered-out groups render their own consistent states without silent axis swapping. "Filter report to this group" applies structured filters (including `benchmarks`), and omitted/empty/`none` skill/MCP values are treated synonymously. `(no skill)` / `(no mcp)` baselines appear only when a real variant exists in the slice.
- **Non-destructive Case matrix drill-down**: clicking (or pressing Enter/Space on) a Case × Cell tile records `focus` / `focuscell` in the URL hash, keeps the full matrix visible, and opens an inline panel with that slice's trials. Applying the slice as a global filter is an explicit separate action.
- **URL-derived drawer scope**: the detail drawer's `←` / `→` collection and `Result i of N` counter are derived deterministically from URL-restorable `nav` + `filters` (`deriveDrawerScope`), preserving displayed row order. Deep links, page reloads, and browser Back/Forward restore the exact case/group/non-passing scope without memory-only state. Re-clicking the active view or dimension tab is a no-op and never pushes duplicate history entries.
- **Global cross-filtering**: status, cell, matrix dimensions (agent/model/skill/MCP), tags, trial, scorer, keyword, case, and histogram score-range filters update every view's KPIs, charts, matrices, and tables together.
- **Evidence-first drill-down**: a right-hand drawer (`640–720px` on desktop, `100vw` on mobile) preserves table context, supports `←` / `→` navigation across filtered results, and provides an explicit **Trial switcher** for sibling trials of the same `(case_id, cell_label)`.
- **Real data only**: `public/sample-report.json` and all tests are generated from real `agore-eval` runs (`fixtures/coding-eval` with `mock` models, real tool calls, workspace snapshots, command rubrics, flaky trials, and step-limit errors). No decorative mocks are used.

---

## 2. Quick start

All engineering commands run from the repository root through `./dx` (toolchain supplied by `mise.toml`):

```bash
# Install dependencies (Node 24 + pnpm 10 via mise)
./dx report-web-install

# Regenerate the real sample payload from fixtures/coding-eval
./dx report-web-sample

# Start the dev server (http://localhost:5173, loads public/sample-report.json)
./dx report-web-dev

# Type-check + unit/interaction tests + single-file build + sync to internal/report/template.html
./dx report-web-check
```

Build outputs:
- `web/report/dist/index.html` (self-contained SPA, ~1.15 MB uncompressed / ~394 KB gzip)
- `internal/report/template.html` (synced `go:embed` default template stamped with `<meta name="agore-report-source-hash">`; `./dx check` runs `TestEmbeddedTemplateMatchesWebSource` in pure Go and fails if `web/report` sources and the embedded template drift, even on clean checkouts without Node)

---

## 3. Generating and upgrading reports

### A. Render directly from `agore-eval` (default)

Both `eval` and `report --format html` write the SPA automatically — no extra flags needed:

```bash
./bin/agore-eval eval eval.yaml
./bin/agore-eval report latest --format html -o report.html
```

To use a custom HTML shell instead of the embedded SPA, pass `--template <file>`.

### B. Upgrade an existing `report.html` in place (no re-run needed)

```bash
node web/report/scripts/apply-template.mjs runs/<run-id>/report.html -o report.spa.html
```

The script extracts the existing `#report-data` JSON, validates it, re-escapes `</` as `<\/`, and writes a self-contained SPA report. You can also open any existing `report.html` (or `run.json` + `results.jsonl` together) from the **Open report** button or drag-and-drop zone in the UI.

---

## 4. Data contract & metric semantics

The embedded payload matches `htmlPayload` in `internal/report/html.go`:

| Field | Source | Notes |
|---|---|---|
| `run` | `core.Run` | `id`, `evaluation`, `version`, `description`, `config_hash`, `source`, `metrics`, `started_at`, `finished_at`, `cells`, `trials` |
| `metrics` | `Summary.Metrics` | Ordered metric keys (`pass_rate`, `pass@k`, `pass^k`, `mean_score`, `cost_usd`, `latency_ms`, `error_rate`, `scorer.<id>`, …) |
| `total` | `Totals` | Run-level aggregates; consumed directly when no filters are active |
| `cells[]` | `CellSummary` | `cell`, `label` (`core.Cell.Label()`), `totals`, `scorers` |
| `results[]` | `htmlResult` | `id`, `case_id`, `trial`, `status`, `cell`, `cell_label`, `tags`, `input`, `final`, `answer`, `error`, `usage`, `scores`, `turns`, `tools`, `diff`, `session_path` |

When filters narrow the result set, `src/lib/metrics.ts` (`aggregate`) recomputes totals using the exact rules of `internal/report/report.go`:

- **Status semantics**: `failed` (grader returned fail), `error` (runtime/driver/grader error), and `skipped` are distinct.
  - `pass_rate = passed / (results - skipped)` (`error` counts in the denominator).
  - `error_rate = errors / results`.
- **Cost accounting**: `Usage.CostUSD` **already includes** `JudgeCostUSD` (`internal/runner/runner.go`). The UI sums only `cost_usd` and displays `judge_cost_usd` as an "included" reference, never adding the two.
- **Mean score**: global `mean_score` is the mean of all non-`skipped` / non-`pending` scorer values (weighted by check count). Per-row score is the mean of active checks for that result.
- **pass@k / pass^k**: unbiased combinatorial estimators grouped by `(cell_label, case_id)` over non-skipped results, with `k = max(maxTrial, 1)` and `kk = min(k, groupTotal)`:
  - `pass@k += 1 - C(total - passed, kk) / C(total, kk)`
  - `pass^k += C(passed, kk) / C(total, kk)`
- **Latency**: integer-truncated mean `sum(latency_ms) / results` (including skipped results). `p50` / `p95` are computed over the filtered rows for context.

---

## 5. Keyboard & accessibility

| Shortcut | Action |
|---|---|
| `/` or `⌘K` / `Ctrl+K` | Focus global keyword search |
| `↑` / `↓` (on table rows) | Move row focus |
| `Enter` / `Space` (on row) | Open Case Detail drawer |
| `←` / `→` (drawer open) | Previous / next result in the filtered list |
| `Esc` | Close drawer; when closed, clear active filters |

Semantic landmarks (`header`, `main`, `section`, `table` with `scope` and `aria-sort`), visible focus rings, `aria-live` result counts, labeled progress bars, and Base UI dialog/select/tab primitives provide screen-reader and keyboard support.

---

## 6. Testing & browser verification

```bash
# Unit tests (Go aggregate parity, diff algorithm, payload/CSV, URL hash)
# + React interaction tests (filtering, matrix drill-down, drawer tabs, trials, MCP/judge)
./dx report-web-test

# Go vet + all Go unit tests + Go build
./dx check

# Headless Chrome file:// smoke test + screenshots (zero external requests, zero console errors)
./dx build
./bin/agore-eval report latest --format html -o /tmp/report.html
./dx report-web-e2e /tmp/report.html /tmp/agore-report-screenshots
```
