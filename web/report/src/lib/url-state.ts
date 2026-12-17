import type { DimensionKey } from "@/lib/dimensions"
import { emptyFilters } from "@/lib/metrics"
import type { FilterState, SortState, StatusFilter } from "@/types/report"

const STATUSES: StatusFilter[] = ["all", "passed", "failed", "error", "skipped"]
const VIEWS: ViewId[] = ["overview", "dimensions", "cases", "failures", "results"]
const DIMS: DimensionKey[] = ["agent", "model", "skill", "mcp", "benchmark", "tag", "scorer"]

export type ViewId = "overview" | "dimensions" | "cases" | "failures" | "results"

export interface NavigationState {
  view: ViewId
  dimension: DimensionKey
  /** Selected dimension group value (Level 1 drill-down). */
  group: string | null
  /** Selected case within the dimension group (Level 2 trial drill-down). */
  dimCase: string | null
  /** Focused case in Cases view (matrix tile drill-down / expanded row), keeps matrix intact. */
  caseId: string | null
  /** Optional focused cell label alongside caseId in Cases view. */
  cell: string | null
}

export const DEFAULT_NAV: NavigationState = {
  view: "overview",
  dimension: "model",
  group: null,
  dimCase: null,
  caseId: null,
  cell: null,
}

export function sameNavigation(a: NavigationState, b: NavigationState): boolean {
  return (
    a.view === b.view &&
    a.dimension === b.dimension &&
    a.group === b.group &&
    a.dimCase === b.dimCase &&
    a.caseId === b.caseId &&
    a.cell === b.cell
  )
}

/**
 * Serializes navigation, filters, sort order, and open drawer into location.hash.
 * Hash state works under file:// with no server and never triggers a network request.
 */
export function filtersToHash(
  filters: FilterState,
  sort?: SortState,
  selectedId?: string | null,
  nav?: NavigationState,
): string {
  const p = new URLSearchParams()
  if (nav && nav.view !== "overview") p.set("view", nav.view)
  if (nav && (nav.view === "dimensions" || nav.group !== null || nav.dimension !== "model")) {
    p.set("dim", nav.dimension)
  }
  if (nav?.group !== null && nav?.group !== undefined) p.set("group", nav.group)
  if (nav?.dimCase) p.set("dimcase", nav.dimCase)
  if (nav?.caseId) p.set("focus", nav.caseId)
  if (nav?.cell) p.set("focuscell", nav.cell)

  if (filters.keyword.trim()) p.set("q", filters.keyword.trim())
  if (filters.status !== "all") p.set("status", filters.status)
  if (filters.cells.length) p.set("cells", filters.cells.join("|"))
  if (filters.agents.length) p.set("agents", filters.agents.join("|"))
  if (filters.models.length) p.set("models", filters.models.join("|"))
  if (filters.skills.length) p.set("skills", filters.skills.join("|"))
  if (filters.mcps.length) p.set("mcps", filters.mcps.join("|"))
  if (filters.benchmarks.length) p.set("benchmarks", filters.benchmarks.join("|"))
  if (filters.tags.length) p.set("tags", filters.tags.join("|"))
  if (filters.trial !== null) p.set("trial", String(filters.trial))
  if (filters.scorer) p.set("scorer", filters.scorer)
  if (filters.caseId) p.set("case", filters.caseId)
  if (filters.scoreRange) p.set("score", `${filters.scoreRange[0]}:${filters.scoreRange[1]}`)
  if (sort && !(sort.field === "status" && sort.direction === "asc")) {
    p.set("sort", `${sort.field}:${sort.direction}`)
  }
  if (selectedId) p.set("result", selectedId)
  const s = p.toString()
  return s ? `#${s}` : ""
}

export function parseHash(hash: string): {
  filters: FilterState
  sort: SortState | null
  selectedId: string | null
  nav: NavigationState
} {
  const filters = emptyFilters()
  const nav: NavigationState = { ...DEFAULT_NAV }
  let sort: SortState | null = null
  let selectedId: string | null = null
  const raw = hash.startsWith("#") ? hash.slice(1) : hash
  if (!raw) return { filters, sort, selectedId, nav }
  const p = new URLSearchParams(raw)

  const view = p.get("view") as ViewId | null
  if (view && VIEWS.includes(view)) nav.view = view
  const dim = p.get("dim") as DimensionKey | null
  if (dim && DIMS.includes(dim)) nav.dimension = dim
  nav.group = p.get("group")
  nav.dimCase = p.get("dimcase")
  if (!nav.group) nav.dimCase = null
  nav.caseId = p.get("focus")
  nav.cell = p.get("focuscell")
  if (!nav.caseId) nav.cell = null

  filters.keyword = p.get("q") ?? ""
  const st = p.get("status") as StatusFilter | null
  if (st && STATUSES.includes(st)) filters.status = st
  const list = (key: string) => (p.get(key) ? p.get(key)!.split("|").filter(Boolean) : [])
  filters.cells = list("cells")
  filters.agents = list("agents")
  filters.models = list("models")
  filters.skills = list("skills")
  filters.mcps = list("mcps")
  filters.benchmarks = list("benchmarks")
  filters.tags = list("tags")
  const trial = Number(p.get("trial"))
  if (Number.isInteger(trial) && trial > 0) filters.trial = trial
  filters.scorer = p.get("scorer")
  filters.caseId = p.get("case")
  const scoreParam = p.get("score")
  if (scoreParam) {
    const [lo, hi] = scoreParam.split(":").map(Number)
    if (Number.isFinite(lo) && Number.isFinite(hi) && lo >= 0 && hi <= 1 && lo <= hi) {
      filters.scoreRange = [lo, hi]
    }
  }
  const sortParam = p.get("sort")
  if (sortParam) {
    const [field, direction] = sortParam.split(":")
    if (field && (direction === "asc" || direction === "desc")) {
      sort = { field: field as SortState["field"], direction }
    }
  }
  selectedId = p.get("result")
  return { filters, sort, selectedId, nav }
}
