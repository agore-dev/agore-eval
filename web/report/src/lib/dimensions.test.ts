import { describe, expect, it } from "vitest"
import sampleJson from "../../public/sample-report.json"
import {
  buildCaseStats,
  buildDimensionGroups,
  defaultDimension,
  deriveDrawerScope,
  dimensionEmptyMessage,
  dimensionToFilterPatch,
  dimensionValues,
  filterByDimensionValue,
} from "@/lib/dimensions"
import { emptyFilters, filterResults, sortResults } from "@/lib/metrics"
import { DEFAULT_NAV } from "@/lib/url-state"
import type { ReportPayload, ReportResult } from "@/types/report"

const sample = sampleJson as unknown as ReportPayload

describe("dimension explorer projections", () => {
  it("enumerates actual values per dimension and treats absent skill/mcp as empty", () => {
    expect(dimensionValues(sample.results, "agent")).toEqual(["loopy", "patcher", "solver"])
    expect(dimensionValues(sample.results, "model")).toEqual(["nova-fast", "nova-pro"])
    expect(dimensionValues(sample.results, "benchmark")).toEqual(["repo-tasks"])
    expect(dimensionValues(sample.results, "skill")).toEqual([])
    expect(dimensionValues(sample.results, "mcp")).toEqual([])
    expect(dimensionValues(sample.results, "tag")).toEqual([
      "files",
      "multi-turn",
      "reasoning",
      "regression",
      "smoke",
      "triage",
    ])
    expect(dimensionValues(sample.results, "scorer")).toEqual(["task_rubric", "trajectory_match"])
  })

  it("includes (none) baseline only when a real skill/MCP variant exists", () => {
    const withSkill: ReportResult[] = [
      { ...sample.results[0], id: "s1", cell: { ...sample.results[0].cell, skill: "pdf" } },
      { ...sample.results[1], id: "s2", cell: { ...sample.results[1].cell, skill: "none" } },
    ]
    expect(dimensionValues(withSkill, "skill")).toEqual(["pdf", "none"])
    expect(filterByDimensionValue(withSkill, "skill", "none")).toHaveLength(1)
    expect(dimensionValues([withSkill[1]], "skill")).toEqual([])
  })

  it("builds model group rankings with Go-aligned metrics, cells, and cases", () => {
    const groups = buildDimensionGroups(sample.results, "model")
    expect(groups.map((g) => g.value)).toEqual(["nova-fast", "nova-pro"])
    for (const g of groups) {
      expect(g.totals.results).toBe(45)
      expect(g.cells.length).toBeGreaterThan(0)
      expect(g.cases).toHaveLength(5)
    }
    const pro = groups.find((g) => g.value === "nova-pro")!
    expect(pro.totals.cost_usd).toBeGreaterThan(groups[0].totals.cost_usd)
    const patcherCell = pro.cells.find((c) => c.label === "agent=patcher model=nova-pro")!
    expect(patcherCell.totals.pass_at_k).toBeCloseTo(0.25)
    expect(patcherCell.totals.pass_hat_k).toBe(0)
  })

  it("handles multi-value tags and scorer slices without double-counting within a group", () => {
    const tags = buildDimensionGroups(sample.results, "tag")
    const smoke = tags.find((g) => g.value === "smoke")!
    expect(smoke.totals.results).toBe(36) // 2 smoke cases × 6 cells × 3 trials
    expect(smoke.cases.map((c) => c.caseId)).toEqual(["configure-port", "read-release-notes"])

    const scorers = buildDimensionGroups(sample.results, "scorer")
    expect(scorers.map((g) => g.value)).toEqual(["task_rubric", "trajectory_match"])
    expect(dimensionToFilterPatch("scorer", "task_rubric")).toEqual({ scorer: "task_rubric" })
    expect(dimensionToFilterPatch("benchmark", "repo-tasks")).toEqual({ benchmarks: ["repo-tasks"] })
  })

  it("derives drawer navigation scope deterministically from URL-restorable nav + filters", () => {
    const sorted = sortResults(sample.results, { field: "status", direction: "asc" })
    const target = sample.results.find(
      (r) => r.case_id === "fix-addition" && r.cell.model === "nova-pro" && r.cell.agent === "patcher" && r.trial === 2,
    )!
    const orderedCellLabels = sample.cells.map((c) => c.label)

    const dimScope = deriveDrawerScope({
      nav: { ...DEFAULT_NAV, view: "dimensions", dimension: "model", group: "nova-pro", dimCase: "fix-addition" },
      filters: emptyFilters(),
      filteredResults: sample.results,
      sortedResults: sorted,
      selectedId: target.id,
      orderedCellLabels,
    })
    expect(dimScope.label).toBe("nova-pro / fix-addition")
    expect(dimScope.results).toHaveLength(9)
    expect(dimScope.results.findIndex((r) => r.id === target.id)).toBe(4)

    const fastTarget = sample.results.find(
      (r) => r.case_id === "fix-addition" && r.cell.model === "nova-fast" && r.cell.agent === "patcher" && r.trial === 2,
    )!
    const caseScope = deriveDrawerScope({
      nav: { ...DEFAULT_NAV, view: "cases", caseId: "fix-addition", cell: "agent=patcher model=nova-fast" },
      filters: emptyFilters(),
      filteredResults: sample.results,
      sortedResults: sorted,
      selectedId: fastTarget.id,
      orderedCellLabels,
    })
    expect(caseScope.results).toHaveLength(3)
    expect(caseScope.label).toBe("patcher · nova-fast / case fix-addition")

    const failuresScope = deriveDrawerScope({
      nav: { ...DEFAULT_NAV, view: "failures" },
      filters: emptyFilters(),
      filteredResults: sample.results,
      sortedResults: sorted,
      selectedId: sample.results.find((r) => r.status === "error")!.id,
    })
    expect(failuresScope.results).toHaveLength(68)
    expect(failuresScope.label).toBe("non-passing trials")

    // Result outside the current nav level falls back to the global filtered view.
    const fallback = deriveDrawerScope({
      nav: { ...DEFAULT_NAV, view: "dimensions", dimension: "model", group: "nova-pro", dimCase: "configure-port" },
      filters: emptyFilters(),
      filteredResults: sample.results,
      sortedResults: sorted,
      selectedId: target.id,
    })
    expect(fallback.label).toBe("filtered view")
    expect(fallback.results).toHaveLength(90)
    expect(defaultDimension(sample.results)).toBe("model")
  })

  it("builds per-case trial stats and contextual empty messages", () => {
    const rows = filterResults(sample.results, { ...emptyFilters(), models: ["nova-pro"] })
    const cases = buildCaseStats(filterByDimensionValue(rows, "agent", "patcher"))
    expect(cases).toHaveLength(5)
    const fix = cases.find((c) => c.caseId === "fix-addition")!
    expect(fix.trials).toBe(3)
    expect(fix.passed).toBe(2)
    expect(fix.failed).toBe(1)
    expect(fix.results).toHaveLength(3)

    expect(dimensionEmptyMessage("skill", false)).toMatch(/No skills/)
    expect(dimensionEmptyMessage("model", true)).toMatch(/filtered slice/)
  })
})
