import { describe, expect, it } from "vitest"
import { cellLabel } from "@/lib/format"
import {
  aggregate,
  buildCaseMatrix,
  buildCellSummaries,
  buildFailureGroups,
  buildScoreHistogram,
  emptyFilters,
  filterResults,
  metricValue,
  sortResults,
} from "@/lib/metrics"
import type { Cell, ReportResult } from "@/types/report"

const cellA: Cell = { agent: "solver", model: "nova-fast", skill: "none", mcp: "none", benchmark: "repo-tasks" }
const cellB: Cell = { agent: "patcher", model: "nova-pro", skill: "pdf", mcp: "none", benchmark: "repo-tasks" }

function row(partial: Partial<ReportResult> & Pick<ReportResult, "id" | "case_id" | "status">): ReportResult {
  const cell = partial.cell ?? cellA
  return {
    trial: 1,
    cell,
    cell_label: cellLabel(cell),
    usage: {},
    ...partial,
  }
}

describe("aggregate (Go report.aggregate parity)", () => {
  it("matches TestBuild totals, status denominators, and latency truncation", () => {
    const results = [
      row({
        id: "1",
        case_id: "c1",
        status: "passed",
        usage: { cost_usd: 0.1, latency_ms: 100 },
        scores: [{ grader_id: "exact", kind: "programmatic", value: 1, label: "pass", status: "scored" }],
      }),
      row({
        id: "2",
        case_id: "c2",
        status: "failed",
        usage: { cost_usd: 0.2, latency_ms: 300 },
        scores: [{ grader_id: "exact", kind: "programmatic", value: 0, label: "fail", status: "scored" }],
      }),
      row({ id: "3", case_id: "c3", status: "error", error: "boom", usage: { latency_ms: 200 } }),
      row({ id: "4", case_id: "c4", status: "skipped", usage: { latency_ms: 100 } }),
    ]
    const t = aggregate(results)
    expect(t.results).toBe(4)
    expect(t.passed).toBe(1)
    expect(t.failed).toBe(1)
    expect(t.errors).toBe(1)
    expect(t.skipped).toBe(1)
    expect(t.pass_rate).toBeCloseTo(1 / 3)
    expect(t.pass_at_k).toBeCloseTo(1 / 3)
    expect(t.pass_hat_k).toBeCloseTo(1 / 3)
    expect(t.mean_score).toBeCloseTo(0.5)
    expect(t.error_rate).toBeCloseTo(0.25)
    expect(t.latency_ms).toBe(175)
    expect(t.scorers?.exact).toMatchObject({ count: 2, passed: 1, errors: 0 })
    expect(t.scorers?.exact.mean).toBeCloseTo(0.5)
  })

  it("never double-counts judge_cost_usd because cost_usd already includes it", () => {
    const t = aggregate([
      row({
        id: "1",
        case_id: "c1",
        status: "passed",
        usage: { cost_usd: 0.05, judge_cost_usd: 0.02 },
        scores: [{ grader_id: "judge", kind: "llm", value: 0.8, cost_usd: 0.02, status: "scored" }],
      }),
    ])
    expect(t.cost_usd).toBeCloseTo(0.05)
  })

  it("computes multi-cell pass@k and pass^k like TestB6", () => {
    const results = [
      row({ id: "a1", case_id: "c1", trial: 1, status: "passed", cell: cellA }),
      row({ id: "a2", case_id: "c1", trial: 2, status: "passed", cell: cellA }),
      row({ id: "b1", case_id: "c1", trial: 1, status: "failed", cell: cellB }),
      row({ id: "b2", case_id: "c1", trial: 2, status: "failed", cell: cellB }),
    ]
    const t = aggregate(results)
    expect(t.pass_rate).toBeCloseTo(0.5)
    expect(t.pass_at_k).toBeCloseTo(0.5)
    expect(t.pass_hat_k).toBeCloseTo(0.5)
    expect(aggregate(results.filter((r) => r.cell_label === cellLabel(cellA))).pass_at_k).toBe(1)
    expect(aggregate(results.filter((r) => r.cell_label === cellLabel(cellB))).pass_hat_k).toBe(0)
  })

  it("computes combinatorial partial pass@3 = 0.5 and pass^3 = 0", () => {
    const results = [
      row({ id: "1", case_id: "c1", trial: 1, status: "passed" }),
      row({ id: "2", case_id: "c1", trial: 2, status: "passed" }),
      row({ id: "3", case_id: "c1", trial: 3, status: "failed" }),
      row({ id: "4", case_id: "c2", trial: 1, status: "failed" }),
      row({ id: "5", case_id: "c2", trial: 2, status: "failed" }),
      row({ id: "6", case_id: "c2", trial: 3, status: "failed" }),
    ]
    const t = aggregate(results)
    expect(t.pass_at_k).toBeCloseTo(0.5)
    expect(t.pass_hat_k).toBeCloseTo(0)
  })

  it("weights scorer means across all active scores and ignores skipped/pending scores", () => {
    const t = aggregate([
      row({
        id: "a1",
        case_id: "a1",
        status: "passed",
        scores: [
          { grader_id: "quality", kind: "llm", value: 0.5, status: "scored" },
          { grader_id: "quality", kind: "llm", value: 1, status: "skipped" },
          { grader_id: "broken", kind: "programmatic", value: 0, status: "error", label: "error" },
        ],
      }),
      row({
        id: "a2",
        case_id: "a2",
        status: "passed",
        scores: [{ grader_id: "quality", kind: "llm", value: 1, status: "scored" }],
      }),
    ])
    expect(metricValue("scorer.quality", t)).toBe("75.0")
    expect(t.scorers?.broken.errors).toBe(1)
    expect(t.scorers?.broken.count).toBe(1)
    expect(t.mean_score).toBeCloseTo(1.5 / 3)
  })
})

describe("filterResults and sortResults", () => {
  const results = [
    row({
      id: "1",
      case_id: "alpha",
      status: "passed",
      tags: ["smoke"],
      cell: cellA,
      usage: { latency_ms: 120, cost_usd: 0.002, input_tokens: 10, output_tokens: 5 },
      scores: [{ grader_id: "exact", kind: "programmatic", value: 1, rationale: "matched", status: "scored" }],
      tools: [{ name: "read_file", turn: 1 }],
    }),
    row({
      id: "2",
      case_id: "beta",
      status: "failed",
      tags: ["regression"],
      cell: cellB,
      usage: { latency_ms: 300, cost_usd: 0.01 },
      scores: [{ grader_id: "rubric", kind: "programmatic", value: 0, label: "fail", rationale: "wrong port", status: "scored" }],
    }),
    row({ id: "3", case_id: "gamma", status: "error", error: "HTTP 401 unauthorized", cell: cellA }),
  ]

  it("filters by status, cell, dimensions, tags, scorer, and multi-token keyword", () => {
    expect(filterResults(results, { ...emptyFilters(), status: "failed" }).map((r) => r.id)).toEqual(["2"])
    expect(filterResults(results, { ...emptyFilters(), cells: [cellLabel(cellA)] }).map((r) => r.id)).toEqual(["1", "3"])
    expect(filterResults(results, { ...emptyFilters(), models: ["nova-pro"] }).map((r) => r.id)).toEqual(["2"])
    expect(filterResults(results, { ...emptyFilters(), skills: ["pdf"] }).map((r) => r.id)).toEqual(["2"])
    expect(filterResults(results, { ...emptyFilters(), benchmarks: ["repo-tasks"] }).map((r) => r.id)).toEqual(["1", "2", "3"])
    expect(filterResults(results, { ...emptyFilters(), benchmarks: ["missing-bench"] })).toEqual([])
    expect(filterResults(results, { ...emptyFilters(), tags: ["smoke"] }).map((r) => r.id)).toEqual(["1"])
    expect(filterResults(results, { ...emptyFilters(), scorer: "rubric" }).map((r) => r.id)).toEqual(["2"])
    expect(filterResults(results, { ...emptyFilters(), keyword: "wrong port" }).map((r) => r.id)).toEqual(["2"])
    expect(filterResults(results, { ...emptyFilters(), keyword: "401 alpha" })).toEqual([])
    expect(filterResults(results, { ...emptyFilters(), keyword: "read_file" }).map((r) => r.id)).toEqual(["1"])
  })

  it("treats omitted, empty, and explicit none skill/mcp values as synonymous", () => {
    const variants = [
      row({ id: "omitted", case_id: "c", status: "passed", cell: { agent: "a", model: "m", benchmark: "b" } }),
      row({ id: "empty", case_id: "c", status: "passed", cell: { agent: "a", model: "m", skill: "", mcp: "", benchmark: "b" } }),
      row({ id: "none", case_id: "c", status: "passed", cell: { agent: "a", model: "m", skill: "none", mcp: "none", benchmark: "b" } }),
      row({ id: "pdf", case_id: "c", status: "passed", cell: { agent: "a", model: "m", skill: "pdf", benchmark: "b" } }),
    ]
    expect(filterResults(variants, { ...emptyFilters(), skills: ["none"] }).map((r) => r.id)).toEqual([
      "omitted",
      "empty",
      "none",
    ])
    expect(filterResults(variants, { ...emptyFilters(), mcps: ["none"] }).map((r) => r.id)).toEqual([
      "omitted",
      "empty",
      "none",
      "pdf",
    ])
  })

  it("sorts by score desc with unscored results last, and latency asc", () => {
    expect(sortResults(results, { field: "score", direction: "desc" }).map((r) => r.id)).toEqual(["1", "2", "3"])
    expect(sortResults(results, { field: "latency_ms", direction: "asc" }).map((r) => r.id)).toEqual(["3", "1", "2"])
    expect(sortResults(results, { field: "status", direction: "asc" }).map((r) => r.id)).toEqual(["3", "2", "1"])
  })
})

describe("chart projections", () => {
  const results = [
    row({ id: "1", case_id: "c1", status: "passed", scores: [{ grader_id: "g", kind: "programmatic", value: 0.95, status: "scored" }] }),
    row({ id: "2", case_id: "c1", trial: 2, status: "failed", scores: [{ grader_id: "g", kind: "programmatic", value: 0.2, label: "fail", rationale: "bad", status: "scored" }] }),
    row({ id: "3", case_id: "c2", status: "error", error: "HTTP 401: unauthorized\nstack", cell: cellB }),
    row({ id: "4", case_id: "c2", status: "error", error: "HTTP 401: unauthorized\nother", cell: cellB }),
  ]

  it("builds Case×Cell matrix with per-case pass rate and error counts", () => {
    const m = buildCaseMatrix(results)
    expect(m.cases).toEqual(["c1", "c2"])
    expect(m.cells).toEqual([cellLabel(cellA), cellLabel(cellB)])
    const c1 = m.byCase.get("c1")!.get(cellLabel(cellA))!
    expect(c1.trials).toBe(2)
    expect(c1.passRate).toBeCloseTo(0.5)
    expect(c1.meanScore).toBeCloseTo(0.575)
    const c2 = m.byCase.get("c2")!.get(cellLabel(cellB))!
    expect(c2.errors).toBe(2)
    expect(c2.meanScore).toBeNull()
  })

  it("bins scored results into a 10-bucket histogram", () => {
    const bins = buildScoreHistogram(results)
    expect(bins).toHaveLength(10)
    expect(bins[9].passed).toBe(1)
    expect(bins[2].failed).toBe(1)
    expect(bins.reduce((s, b) => s + b.total, 0)).toBe(2)
  })

  it("groups errors and failures by root cause", () => {
    const groups = buildFailureGroups(results)
    expect(groups[0]).toMatchObject({ kind: "error", count: 2, sample: "HTTP 401: unauthorized" })
    expect(groups[1]).toMatchObject({ kind: "failed", count: 1, sample: "bad" })
  })

  it("derives filtered per-cell summaries in stable cell order", () => {
    const failedOnly = results.filter((r) => r.status === "failed")
    const summaries = buildCellSummaries(failedOnly, [cellLabel(cellB), cellLabel(cellA)])
    expect(summaries).toHaveLength(1)
    expect(summaries[0].label).toBe(cellLabel(cellA))
    expect(summaries[0].totals.results).toBe(1)
    expect(summaries[0].totals.pass_rate).toBe(0)
    expect(metricValue("pass_rate", summaries[0].totals)).toBe("0.0%")
  })

  it("uses structured filters for empty error messages and empty failure rationales", () => {
    const edge = [
      row({ id: "e1", case_id: "no-msg", status: "error", error: "" }),
      row({
        id: "f1",
        case_id: "no-rationale",
        status: "failed",
        scores: [{ grader_id: "exact", kind: "programmatic", value: 0, label: "fail", rationale: "", status: "scored" }],
      }),
    ]
    const groups = buildFailureGroups(edge)
    expect(groups).toHaveLength(2)
    for (const g of groups) {
      const matched = filterResults(edge, { ...emptyFilters(), status: "all", keyword: "", scorer: null, ...g.filter })
      expect(matched.length).toBeGreaterThan(0)
      expect(matched.map((r) => r.id)).toContain(g.resultIds[0])
    }
  })
})
