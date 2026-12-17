import {
  activeScores,
  cellLabel,
  firstLine,
  formatPercent,
  formatScore,
  resultCellLabel,
  resultScore,
  truncate,
} from "@/lib/format"
import type {
  CellSummary,
  FilterState,
  ReportResult,
  ScorerSummary,
  SortState,
  StatusFilter,
  Totals,
} from "@/types/report"

export function comb(n: number, k: number): number {
  if (k < 0 || k > n) return 0
  const kk = k > n - k ? n - k : k
  let r = 1
  for (let i = 1; i <= kk; i++) {
    r = (r * (n - kk + i)) / i
  }
  return r
}

/**
 * Client-side aggregation that mirrors internal/report/report.go aggregate() exactly.
 * Used when global filters narrow the result set; unfiltered views read payload.total directly.
 */
export function aggregate(results: ReportResult[]): Totals {
  const t: Totals = {
    results: 0,
    passed: 0,
    failed: 0,
    errors: 0,
    skipped: 0,
    pass_rate: 0,
    pass_at_k: 0,
    pass_hat_k: 0,
    error_rate: 0,
    mean_score: 0,
    cost_usd: 0,
    latency_ms: 0,
    scorers: {},
  }
  let scoreSum = 0
  let scoreCount = 0
  let latencySum = 0
  let maxTrial = 0
  const byGroup = new Map<string, { total: number; passed: number }>()

  for (const r of results) {
    t.results++
    if (r.trial > maxTrial) maxTrial = r.trial
    switch (r.status) {
      case "passed":
        t.passed++
        break
      case "failed":
        t.failed++
        break
      case "error":
        t.errors++
        break
      case "skipped":
        t.skipped++
        break
    }
    if (r.status !== "skipped") {
      const key = `${resultCellLabel(r)}\x00${r.case_id}`
      const g = byGroup.get(key) ?? { total: 0, passed: 0 }
      g.total++
      if (r.status === "passed") g.passed++
      byGroup.set(key, g)
    }
    // Usage.CostUSD already includes JudgeCostUSD (internal/runner/runner.go).
    t.cost_usd += r.usage?.cost_usd ?? 0
    latencySum += r.usage?.latency_ms ?? 0

    for (const s of r.scores ?? []) {
      if (s.status === "skipped" || s.status === "pending") continue
      const value = s.value || 0
      scoreSum += value
      scoreCount++
      const ss = t.scorers![s.grader_id] ?? { count: 0, errors: 0, passed: 0, mean: 0, pass_rate: 0 }
      ss.count++
      ss.mean += value
      if (s.status === "error") ss.errors++
      if (s.label === "pass" || (!s.label && value >= 0.5)) ss.passed++
      t.scorers![s.grader_id] = ss
    }
  }

  const scored = t.results - t.skipped
  if (scored > 0) t.pass_rate = t.passed / scored

  if (byGroup.size > 0) {
    const k = Math.max(maxTrial, 1)
    let atK = 0
    let hatK = 0
    for (const c of byGroup.values()) {
      const kk = Math.min(k, c.total)
      if (kk < 1) continue
      const d = comb(c.total, kk)
      atK += 1 - comb(c.total - c.passed, kk) / d
      hatK += comb(c.passed, kk) / d
    }
    t.pass_at_k = atK / byGroup.size
    t.pass_hat_k = hatK / byGroup.size
  }

  if (t.results > 0) {
    t.error_rate = t.errors / t.results
    t.latency_ms = Math.trunc(latencySum / t.results)
  }
  if (scoreCount > 0) t.mean_score = scoreSum / scoreCount

  for (const ss of Object.values(t.scorers!)) {
    if (ss.count > 0) {
      ss.mean /= ss.count
      ss.pass_rate = ss.passed / ss.count
    }
  }
  return t
}

/**
 * Derives per-cell summaries for the current (possibly filtered) result slice,
 * preserving the run's cell ordering and computing Go-aligned totals + scorers.
 */
export function buildCellSummaries(results: ReportResult[], orderedLabels: string[]): CellSummary[] {
  const groups = new Map<string, ReportResult[]>()
  for (const label of orderedLabels) groups.set(label, [])
  for (const r of results) {
    const label = resultCellLabel(r)
    const list = groups.get(label)
    if (list) list.push(r)
    else groups.set(label, [r])
  }
  const out: CellSummary[] = []
  for (const [label, rows] of groups) {
    if (rows.length === 0) continue
    const totals = aggregate(rows)
    out.push({ cell: rows[0].cell, label, totals, scorers: totals.scorers })
  }
  return out
}

export function metricValue(
  metric: string,
  totals: Totals,
  scorers?: Record<string, ScorerSummary>,
): string {
  const sc = scorers ?? totals.scorers
  switch (metric) {
    case "pass_rate":
      return formatPercent(totals.pass_rate)
    case "pass@k":
    case "pass_at_k":
      return formatPercent(totals.pass_at_k)
    case "pass^k":
    case "pass_hat_k":
      return formatPercent(totals.pass_hat_k)
    case "mean_score":
      return formatScore(totals.mean_score)
    case "cost_usd":
      return `$${totals.cost_usd.toFixed(4)}`
    case "latency_ms":
      return `${Math.round(totals.latency_ms)} ms`
    case "error_rate":
      return formatPercent(totals.error_rate)
    case "total":
      return String(totals.results)
    case "passed":
      return String(totals.passed)
    case "failed":
      return String(totals.failed)
    case "errors":
      return String(totals.errors)
    case "skipped":
      return String(totals.skipped)
    default: {
      if (metric.startsWith("scorer.")) {
        const id = metric.slice(7)
        const ss = sc?.[id]
        return ss && ss.count > 0 ? formatScore(ss.mean) : "-"
      }
      return ""
    }
  }
}

export function metricLabel(metric: string): string {
  switch (metric) {
    case "pass_rate":
      return "Pass rate"
    case "pass@k":
    case "pass_at_k":
      return "pass@k"
    case "pass^k":
    case "pass_hat_k":
      return "pass^k"
    case "mean_score":
      return "Mean score"
    case "cost_usd":
      return "Cost (USD)"
    case "latency_ms":
      return "Avg latency"
    case "error_rate":
      return "Error rate"
    default:
      return metric.startsWith("scorer.") ? metric.slice(7) : metric
  }
}

export function isDefaultFilters(f: FilterState): boolean {
  return (
    f.keyword.trim() === "" &&
    f.status === "all" &&
    f.cells.length === 0 &&
    f.agents.length === 0 &&
    f.models.length === 0 &&
    f.skills.length === 0 &&
    f.mcps.length === 0 &&
    f.benchmarks.length === 0 &&
    f.tags.length === 0 &&
    f.trial === null &&
    f.scorer === null &&
    f.caseId === null &&
    f.scoreRange === null
  )
}

export function emptyFilters(): FilterState {
  return {
    keyword: "",
    status: "all",
    cells: [],
    agents: [],
    models: [],
    skills: [],
    mcps: [],
    benchmarks: [],
    tags: [],
    trial: null,
    scorer: null,
    caseId: null,
    scoreRange: null,
  }
}

export function matchesKeyword(r: ReportResult, keyword: string): boolean {
  const kw = keyword.trim().toLowerCase()
  if (!kw) return true
  const haystack = [
    r.case_id,
    r.cell_label,
    cellLabel(r.cell),
    r.cell.benchmark,
    r.input,
    r.final,
    r.answer,
    r.error,
    ...(r.tags ?? []),
    ...(r.scores ?? []).flatMap((s) => [s.grader_id, s.rationale, ...(s.evidence ?? [])]),
    ...(r.tools ?? []).map((t) => t.name),
  ]
    .filter(Boolean)
    .join("\n")
    .toLowerCase()
  return kw.split(/\s+/).every((token) => haystack.includes(token))
}

export function matchesStatus(status: ReportResult["status"], filter: StatusFilter): boolean {
  if (filter === "all") return true
  return status === filter
}

export function filterResults(results: ReportResult[], f: FilterState): ReportResult[] {
  return results.filter((r) => {
    if (!matchesStatus(r.status, f.status)) return false
    const label = resultCellLabel(r)
    if (f.cells.length > 0 && !f.cells.includes(label)) return false
    if (f.agents.length > 0 && (!r.cell.agent || !f.agents.includes(r.cell.agent))) return false
    if (f.models.length > 0 && (!r.cell.model || !f.models.includes(r.cell.model))) return false
    // Omitted/empty skill and mcp are synonymous with explicit "none".
    if (f.skills.length > 0 && !f.skills.includes(r.cell.skill || "none")) return false
    if (f.mcps.length > 0 && !f.mcps.includes(r.cell.mcp || "none")) return false
    if (f.benchmarks.length > 0 && !f.benchmarks.includes(r.cell.benchmark)) return false
    if (f.tags.length > 0 && !(r.tags ?? []).some((t) => f.tags.includes(t))) return false
    if (f.trial !== null && r.trial !== f.trial) return false
    if (f.scorer !== null && !(r.scores ?? []).some((s) => s.grader_id === f.scorer && s.status !== "skipped" && s.status !== "pending")) {
      return false
    }
    if (f.caseId !== null && r.case_id !== f.caseId) return false
    if (f.scoreRange !== null) {
      const s = resultScore(r)
      if (s === null || s < f.scoreRange[0] || s > f.scoreRange[1]) return false
    }
    return matchesKeyword(r, f.keyword)
  })
}

const STATUS_ORDER: Record<string, number> = { error: 0, failed: 1, passed: 2, skipped: 3, running: 4, pending: 5 }

export function compareResults(a: ReportResult, b: ReportResult, sort: SortState): number {
  const dir = sort.direction === "asc" ? 1 : -1
  let cmp = 0
  switch (sort.field) {
    case "status":
      cmp = (STATUS_ORDER[a.status] ?? 9) - (STATUS_ORDER[b.status] ?? 9)
      break
    case "case_id":
      cmp = a.case_id.localeCompare(b.case_id)
      break
    case "cell_label":
      cmp = resultCellLabel(a).localeCompare(resultCellLabel(b))
      break
    case "trial":
      cmp = a.trial - b.trial
      break
    case "score":
      cmp = (resultScore(a) ?? -1) - (resultScore(b) ?? -1)
      break
    case "latency_ms":
      cmp = (a.usage?.latency_ms ?? 0) - (b.usage?.latency_ms ?? 0)
      break
    case "cost_usd":
      cmp = (a.usage?.cost_usd ?? 0) - (b.usage?.cost_usd ?? 0)
      break
    case "tokens":
      cmp =
        (a.usage?.input_tokens ?? 0) +
        (a.usage?.output_tokens ?? 0) -
        ((b.usage?.input_tokens ?? 0) + (b.usage?.output_tokens ?? 0))
      break
    case "steps":
      cmp = (a.usage?.steps ?? 0) - (b.usage?.steps ?? 0)
      break
  }
  if (cmp !== 0) return cmp * dir
  // Deterministic tie-breaker matching core.SortResults.
  const la = resultCellLabel(a)
  const lb = resultCellLabel(b)
  if (la !== lb) return la.localeCompare(lb)
  if (a.case_id !== b.case_id) return a.case_id.localeCompare(b.case_id)
  return a.trial - b.trial
}

export function sortResults(results: ReportResult[], sort: SortState): ReportResult[] {
  return [...results].sort((a, b) => compareResults(a, b, sort))
}

export interface MatrixCell {
  caseId: string
  cellLabel: string
  trials: number
  passed: number
  failed: number
  errors: number
  skipped: number
  scoredCount: number
  meanScore: number | null
  passRate: number
  resultIds: string[]
}

export interface CaseMatrix {
  cases: string[]
  cells: string[]
  byCase: Map<string, Map<string, MatrixCell>>
  /** Worst-case (lowest pass rate) cases first when sorted by attention. */
  caseAttention: Map<string, number>
}

export function buildCaseMatrix(results: ReportResult[], orderedCells?: string[]): CaseMatrix {
  const caseSet = new Set<string>()
  const cellSet = new Set<string>(orderedCells ?? [])
  const byCase = new Map<string, Map<string, MatrixCell>>()

  for (const r of results) {
    caseSet.add(r.case_id)
    const cl = resultCellLabel(r)
    cellSet.add(cl)
    let row = byCase.get(r.case_id)
    if (!row) {
      row = new Map()
      byCase.set(r.case_id, row)
    }
    let mc = row.get(cl)
    if (!mc) {
      mc = {
        caseId: r.case_id,
        cellLabel: cl,
        trials: 0,
        passed: 0,
        failed: 0,
        errors: 0,
        skipped: 0,
        scoredCount: 0,
        meanScore: null,
        passRate: 0,
        resultIds: [],
      }
      row.set(cl, mc)
    }
    mc.trials++
    mc.resultIds.push(r.id)
    if (r.status === "passed") mc.passed++
    else if (r.status === "failed") mc.failed++
    else if (r.status === "error") mc.errors++
    else if (r.status === "skipped") mc.skipped++
    const sc = resultScore(r)
    if (sc !== null) {
      mc.meanScore = (mc.meanScore ?? 0) + sc
      mc.scoredCount++
    }
  }

  const cases = [...caseSet].sort()
  const cells = [...cellSet]
  const caseAttention = new Map<string, number>()

  for (const [caseId, row] of byCase) {
    let worst = 1
    for (const mc of row.values()) {
      if (mc.scoredCount > 0 && mc.meanScore !== null) mc.meanScore /= mc.scoredCount
      const denom = mc.trials - mc.skipped
      mc.passRate = denom > 0 ? mc.passed / denom : 0
      if (denom > 0 && mc.passRate < worst) worst = mc.passRate
    }
    caseAttention.set(caseId, worst)
  }

  return { cases, cells, byCase, caseAttention }
}

export interface HistogramBin {
  label: string
  min: number
  max: number
  passed: number
  failed: number
  error: number
  skipped: number
  total: number
  resultIds: string[]
}

/** Score histogram in 0.1 (10-point) bins; unscored results are grouped separately if requested. */
export function buildScoreHistogram(results: ReportResult[], bins = 10): HistogramBin[] {
  const out: HistogramBin[] = Array.from({ length: bins }, (_, i) => {
    const min = i / bins
    const max = (i + 1) / bins
    return {
      label: `${Math.round(min * 100)}–${Math.round(max * 100)}`,
      min,
      max,
      passed: 0,
      failed: 0,
      error: 0,
      skipped: 0,
      total: 0,
      resultIds: [],
    }
  })
  for (const r of results) {
    const s = resultScore(r)
    if (s === null) continue
    const idx = Math.min(bins - 1, Math.max(0, Math.floor(s * bins)))
    const bin = out[idx]
    bin[r.status as "passed" | "failed" | "error" | "skipped"]++
    bin.total++
    bin.resultIds.push(r.id)
  }
  return out
}

export interface FailureGroup {
  key: string
  kind: "error" | "failed"
  count: number
  sample: string
  /** Structured filter applied on click; never relies on synthetic fallback text matching. */
  filter: Partial<FilterState>
  resultIds: string[]
}

/** Groups errors by their normalized message and failures by their primary failing scorer rationale. */
export function buildFailureGroups(results: ReportResult[], limit = 6): FailureGroup[] {
  const groups = new Map<string, FailureGroup>()
  for (const r of results) {
    if (r.status === "error") {
      const rawMsg = firstLine(r.error).trim()
      const msg = rawMsg || "Unknown runtime error (no error message recorded)"
      const key = `error:${truncate(msg, 140)}`
      const g = groups.get(key) ?? {
        key,
        kind: "error" as const,
        count: 0,
        sample: msg,
        filter: rawMsg ? { keyword: rawMsg } : { status: "error" as const },
        resultIds: [],
      }
      g.count++
      g.resultIds.push(r.id)
      groups.set(key, g)
    } else if (r.status === "failed") {
      const failing = activeScores(r.scores).filter(
        (s) => s.label === "fail" || (!s.label && s.value < 0.5),
      )
      const primary = failing[0]
      const rawMsg = firstLine(primary?.rationale).trim()
      const scorerId = primary?.grader_id ?? null
      const msg = rawMsg || `Failed ${scorerId ?? "scorer"} (no rationale recorded)`
      const key = `failed:${scorerId ?? "unknown"}:${truncate(msg, 100)}`
      const g = groups.get(key) ?? {
        key,
        kind: "failed" as const,
        count: 0,
        sample: msg,
        filter: rawMsg ? { keyword: rawMsg } : { status: "failed" as const, scorer: scorerId },
        resultIds: [],
      }
      g.count++
      g.resultIds.push(r.id)
      groups.set(key, g)
    }
  }
  return [...groups.values()].sort((a, b) => b.count - a.count).slice(0, limit)
}

/** Shared ordering for non-passing trials (errors first, then failures) in Failures view and drawer scope. */
export function sortFailureTrials(results: ReportResult[]): ReportResult[] {
  return results
    .filter((r) => r.status === "failed" || r.status === "error")
    .sort((a, b) => (a.status === b.status ? a.case_id.localeCompare(b.case_id) || a.trial - b.trial : a.status === "error" ? -1 : 1))
}

export function countActiveFilterDimensions(f: FilterState): number {
  let n = 0
  if (f.keyword.trim()) n++
  if (f.status !== "all") n++
  n += f.cells.length + f.agents.length + f.models.length + f.skills.length + f.mcps.length + f.benchmarks.length + f.tags.length
  if (f.trial !== null) n++
  if (f.scorer !== null) n++
  if (f.caseId !== null) n++
  if (f.scoreRange !== null) n++
  return n
}
