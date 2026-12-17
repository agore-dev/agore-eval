import { activeScores, resultCellLabel, resultScore } from "@/lib/format"
import { aggregate, buildCellSummaries, sortFailureTrials } from "@/lib/metrics"
import type { NavigationState } from "@/lib/url-state"
import type { CellSummary, FilterState, ReportResult, Totals } from "@/types/report"

export type DimensionKey = "agent" | "model" | "skill" | "mcp" | "benchmark" | "tag" | "scorer"

export const DIMENSIONS: { key: DimensionKey; label: string; description: string }[] = [
  { key: "agent", label: "Agent", description: "Compare agent drivers and instructions" },
  { key: "model", label: "Model", description: "Compare model endpoints and cost tiers" },
  { key: "skill", label: "Skill", description: "Compare installed skill variants" },
  { key: "mcp", label: "MCP", description: "Compare MCP server configurations" },
  { key: "benchmark", label: "Benchmark", description: "Compare benchmark suites" },
  { key: "tag", label: "Tag", description: "Slice by case tags (multi-value)" },
  { key: "scorer", label: "Scorer", description: "Slice by grader checks" },
]

/** Distinct values present for a dimension. "none" skill/mcp is shown only when a real variant exists. */
export function dimensionValues(results: ReportResult[], dim: DimensionKey): string[] {
  const values = new Set<string>()
  let hasNonNoneVariant = false
  for (const r of results) {
    switch (dim) {
      case "agent":
        if (r.cell.agent) values.add(r.cell.agent)
        break
      case "model":
        if (r.cell.model) values.add(r.cell.model)
        break
      case "benchmark":
        if (r.cell.benchmark) values.add(r.cell.benchmark)
        break
      case "skill":
      case "mcp": {
        const v = r.cell[dim]
        if (v && v !== "none") {
          values.add(v)
          hasNonNoneVariant = true
        }
        break
      }
      case "tag":
        for (const t of r.tags ?? []) if (t) values.add(t)
        break
      case "scorer":
        for (const s of activeScores(r.scores)) if (s.grader_id) values.add(s.grader_id)
        break
    }
  }
  if ((dim === "skill" || dim === "mcp") && hasNonNoneVariant) {
    for (const r of results) {
      const v = r.cell[dim]
      if (!v || v === "none") values.add("none")
    }
  }
  return [...values].sort((a, b) => {
    if (a === "none") return 1
    if (b === "none") return -1
    return a.localeCompare(b)
  })
}

export function matchesDimensionValue(r: ReportResult, dim: DimensionKey, value: string): boolean {
  switch (dim) {
    case "agent":
      return r.cell.agent === value
    case "model":
      return r.cell.model === value
    case "benchmark":
      return r.cell.benchmark === value
    case "skill":
    case "mcp":
      return (r.cell[dim] || "none") === value
    case "tag":
      return (r.tags ?? []).includes(value)
    case "scorer":
      return activeScores(r.scores).some((s) => s.grader_id === value)
  }
}

export function filterByDimensionValue(results: ReportResult[], dim: DimensionKey, value: string): ReportResult[] {
  return results.filter((r) => matchesDimensionValue(r, dim, value))
}

/** Maps a dimension selection to the equivalent global FilterState patch where applicable. */
export function dimensionToFilterPatch(dim: DimensionKey, value: string) {
  switch (dim) {
    case "agent":
      return { agents: [value] }
    case "model":
      return { models: [value] }
    case "skill":
      return { skills: [value] }
    case "mcp":
      return { mcps: [value] }
    case "tag":
      return { tags: [value] }
    case "scorer":
      return { scorer: value }
    case "benchmark":
      return { benchmarks: [value] }
  }
}

const DEFAULT_DIM_PRIORITY: DimensionKey[] = ["model", "agent", "tag", "scorer", "benchmark", "skill", "mcp"]

/** Picks the initial dimension when navigating to Dimensions without an explicit axis. */
export function defaultDimension(results: ReportResult[]): DimensionKey {
  for (const key of DEFAULT_DIM_PRIORITY) {
    if (dimensionValues(results, key).length > 0) return key
  }
  return "model"
}

export interface DrawerScope {
  results: ReportResult[]
  label: string
}

/**
 * Deterministically derives the detail drawer's navigation collection from URL-restorable
 * state (nav + filters + selected result). Survives refresh, deep links, and Back/Forward
 * without relying on in-memory component state.
 */
export function deriveDrawerScope(input: {
  nav: NavigationState
  filters: FilterState
  filteredResults: ReportResult[]
  sortedResults: ReportResult[]
  selectedId: string | null
  orderedCellLabels?: string[]
}): DrawerScope {
  const { nav, filters, filteredResults, sortedResults, selectedId, orderedCellLabels = [] } = input
  if (!selectedId) return { results: sortedResults, label: "filtered view" }

  if (nav.view === "dimensions" && nav.group !== null) {
    const groups = buildDimensionGroups(filteredResults, nav.dimension, orderedCellLabels)
    const group = groups.find((g) => g.value === nav.group)
    if (group) {
      if (nav.dimCase) {
        const stat = group.cases.find((c) => c.caseId === nav.dimCase)
        if (stat?.results.some((r) => r.id === selectedId)) {
          return { results: stat.results, label: `${group.label} / ${stat.caseId}` }
        }
        // At a case-trial level, never navigate trials outside the visible case table.
        return { results: sortedResults, label: "filtered view" }
      }
      const groupRows = filterByDimensionValue(filteredResults, nav.dimension, nav.group)
      if (groupRows.some((r) => r.id === selectedId)) {
        return { results: groupRows, label: group.label }
      }
    }
  }

  if (nav.view === "cases") {
    const focusCase = nav.caseId ?? filters.caseId
    if (focusCase) {
      const allCaseRows = buildCaseStats(filteredResults).find((c) => c.caseId === focusCase)?.results ?? []
      const scopedRows = nav.cell ? allCaseRows.filter((r) => resultCellLabel(r) === nav.cell) : allCaseRows
      if (scopedRows.some((r) => r.id === selectedId)) {
        const cellPart = nav.cell ? `${shortLabel(nav.cell)} / ` : ""
        return { results: scopedRows, label: `${cellPart}case ${focusCase}` }
      }
    }
  }

  if (nav.view === "failures") {
    const issues = sortFailureTrials(filteredResults)
    if (issues.some((r) => r.id === selectedId)) {
      return { results: issues, label: "non-passing trials" }
    }
  }

  return { results: sortedResults, label: "filtered view" }
}

function shortLabel(label: string): string {
  return label
    .split(" ")
    .map((p) => {
      const i = p.indexOf("=")
      return i >= 0 ? p.slice(i + 1) : p
    })
    .join(" · ")
}

export interface CaseStat {
  caseId: string
  trials: number
  passed: number
  failed: number
  errors: number
  skipped: number
  passRate: number
  meanScore: number | null
  costUsd: number
  latencyMs: number
  results: ReportResult[]
}

export function buildCaseStats(results: ReportResult[]): CaseStat[] {
  const byCase = new Map<string, ReportResult[]>()
  for (const r of results) {
    const list = byCase.get(r.case_id) ?? []
    list.push(r)
    byCase.set(r.case_id, list)
  }
  const out: CaseStat[] = []
  for (const [caseId, rows] of byCase) {
    const sorted = [...rows].sort((a, b) => resultCellLabel(a).localeCompare(resultCellLabel(b)) || a.trial - b.trial)
    const t = aggregate(sorted)
    let scoreSum = 0
    let scoreCount = 0
    for (const r of sorted) {
      const s = resultScore(r)
      if (s !== null) {
        scoreSum += s
        scoreCount++
      }
    }
    out.push({
      caseId,
      trials: t.results,
      passed: t.passed,
      failed: t.failed,
      errors: t.errors,
      skipped: t.skipped,
      passRate: t.pass_rate,
      meanScore: scoreCount > 0 ? scoreSum / scoreCount : null,
      costUsd: t.cost_usd,
      latencyMs: t.latency_ms,
      results: sorted,
    })
  }
  return out.sort((a, b) => a.caseId.localeCompare(b.caseId))
}

export interface DimensionGroupStat {
  value: string
  label: string
  totals: Totals
  scorers: NonNullable<Totals["scorers"]>
  cells: CellSummary[]
  cases: CaseStat[]
}

export function buildDimensionGroups(results: ReportResult[], dim: DimensionKey, orderedCellLabels: string[] = []): DimensionGroupStat[] {
  const values = dimensionValues(results, dim)
  return values
    .map((value) => {
      const rows = filterByDimensionValue(results, dim, value)
      const totals = aggregate(rows)
      return {
        value,
        label: dim === "skill" || dim === "mcp" ? (value === "none" ? `(no ${dim})` : value) : value,
        totals,
        scorers: totals.scorers ?? {},
        cells: buildCellSummaries(rows, orderedCellLabels),
        cases: buildCaseStats(rows),
      }
    })
    .sort((a, b) => b.totals.results - a.totals.results || a.value.localeCompare(b.value))
}

export function dimensionEmptyMessage(dim: DimensionKey, hasActiveFilters: boolean): string {
  if (hasActiveFilters) return `No ${dim} values remain in the current filtered slice. Clear or broaden filters to explore this dimension.`
  switch (dim) {
    case "skill":
      return "No skills were installed in this run (all cells use skill=none)."
    case "mcp":
      return "No MCP servers were configured in this run (all cells use mcp=none)."
    case "tag":
      return "No cases in this run define tags."
    case "scorer":
      return "No active scorer results were recorded in this run."
    default:
      return `No ${dim} values were recorded in this run.`
  }
}
