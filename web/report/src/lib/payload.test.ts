import { describe, expect, it } from "vitest"
import {
  PAYLOAD_PLACEHOLDER,
  ReportParseError,
  extractPayloadFromHtml,
  parsePayloadJson,
  payloadFromRunAndResults,
  readEmbeddedPayload,
  resultsToCsv,
} from "@/lib/payload"
import { filtersToHash, parseHash } from "@/lib/url-state"
import { emptyFilters } from "@/lib/metrics"
import type { ReportPayload } from "@/types/report"

const payload: ReportPayload = {
  run: {
    id: "run_1",
    evaluation: "sample </script>",
    config_hash: "abc",
    started_at: "2026-12-16T00:00:00Z",
    cells: [{ agent: "a", model: "m", benchmark: "b" }],
    trials: 1,
    results_file: "results.jsonl",
  },
  metrics: ["pass_rate"],
  total: {
    results: 1,
    passed: 1,
    failed: 0,
    errors: 0,
    skipped: 0,
    pass_rate: 1,
    pass_at_k: 1,
    pass_hat_k: 1,
    error_rate: 0,
    mean_score: 1,
    cost_usd: 0.01,
    latency_ms: 42,
  },
  cells: [],
  results: [
    {
      id: "r1",
      case_id: "c1",
      trial: 1,
      status: "passed",
      cell: { agent: "a", model: "m", benchmark: "b" },
      cell_label: "agent=a model=m",
      usage: { cost_usd: 0.01, latency_ms: 42 },
      final: 'hello, "world"\nsecond line',
    },
  ],
}

describe("payload parsing and file:// embedding", () => {
  it("round-trips Go's <\\/script escaping", () => {
    const raw = JSON.stringify(payload).replace(/<\//g, "<\\/")
    const parsed = parsePayloadJson(raw)
    expect(parsed.run.evaluation).toBe("sample </script>")
  })

  it("extracts payload from a full report.html document", () => {
    const raw = JSON.stringify(payload).replace(/<\//g, "<\\/")
    const html = `<!doctype html><html><body><script id="report-data" type="application/json">${raw}</script></body></html>`
    expect(extractPayloadFromHtml(html).run.id).toBe("run_1")

    document.body.innerHTML = `<script id="report-data" type="application/json">${raw}</script>`
    expect(readEmbeddedPayload()?.run.id).toBe("run_1")
    document.body.innerHTML = ""
  })

  it("rejects unpopulated placeholders and summary-only JSON with actionable errors", () => {
    expect(() => parsePayloadJson(PAYLOAD_PLACEHOLDER)).toThrow(ReportParseError)
    expect(() => parsePayloadJson('{"run":{"id":"r"},"total":{}}')).toThrow(/summary\.json/)
    expect(() => extractPayloadFromHtml("<html><body>nope</body></html>")).toThrow(/report-data/)
  })

  it("converts raw run.json + results.jsonl into a complete payload", () => {
    const converted = payloadFromRunAndResults(payload.run, [
      { ...payload.results[0], cell_label: "" },
    ])
    expect(converted.cells).toHaveLength(1)
    expect(converted.cells[0].label).toBe("agent=a model=m")
    expect(converted.total.pass_rate).toBe(1)
  })

  it("escapes CSV fields containing quotes, commas, and newlines", () => {
    const csv = resultsToCsv(payload.results)
    const lines = csv.split("\n")
    expect(lines[0]).toContain("case_id,cell_label")
    expect(csv).toContain('"hello, ""world""\nsecond line"')
  })

  it("neutralizes CSV formula injection while leaving plain numbers untouched", () => {
    const hostile = [
      { ...payload.results[0], id: "=1+1", case_id: "+SUM(A1:A2)", final: "@cmd|' /C calc'!A0" },
      { ...payload.results[0], id: "\t=HYPERLINK(1)", case_id: "\r=cmd", error: "  -2+3" },
      { ...payload.results[0], id: "-12.5", case_id: "+3", final: " -0.25 ", error: "1e5" },
    ]
    const csv = resultsToCsv(hostile)
    expect(csv).toContain(`"'=1+1","'+SUM(A1:A2)"`)
    expect(csv).toContain(`"'\t=HYPERLINK(1)","'\r=cmd"`)
    expect(csv).toContain(`"'  -2+3"`)
    expect(csv).not.toContain(`"'-12.5"`)
    expect(csv).toContain("-12.5,+3")
    expect(csv).toContain("1e5, -0.25 ")
    expect(csv).toContain(`"'+SUM(A1:A2)"`)

    const quoteFormula = resultsToCsv([{ ...payload.results[0], final: `=HYPERLINK("http://x","click")` }])
    expect(quoteFormula).toContain(`"'=HYPERLINK(""http://x"",""click"")"`)
  })

  it("parses JSON natively without rewriting <\\/ sequences", () => {
    const raw = '{"run":{"id":"run_<\\/script>"},"total":{},"cells":[],"results":[],"backslash":"\\\\<\\/"}'
    const parsed = parsePayloadJson(raw) as unknown as ReportPayload & { backslash: string }
    expect(parsed.run.id).toBe("run_</script>")
    expect(parsed.backslash).toBe("\\</")
  })
})

describe("URL hash filter state (file:// safe)", () => {
  it("round-trips filters, sort, and selected result", () => {
    const filters = {
      ...emptyFilters(),
      keyword: "port 9090",
      status: "failed" as const,
      cells: ["agent=solver model=nova-fast", "agent=patcher model=nova-pro"],
      benchmarks: ["repo-tasks"],
      tags: ["smoke", "回归"],
      trial: 2,
      scorer: "task_rubric",
    }
    const nav = {
      view: "dimensions" as const,
      dimension: "model" as const,
      group: "nova-pro",
      dimCase: "fix-addition",
      caseId: null,
      cell: null,
    }
    const hash = filtersToHash(filters, { field: "latency_ms", direction: "desc" }, "run-001", nav)
    const parsed = parseHash(hash)
    expect(parsed.filters).toEqual(filters)
    expect(parsed.sort).toEqual({ field: "latency_ms", direction: "desc" })
    expect(parsed.selectedId).toBe("run-001")
    expect(parsed.nav).toEqual(nav)

    const caseNav = { ...nav, view: "cases" as const, group: null, dimCase: null, caseId: "fix-addition", cell: "agent=patcher model=nova-fast" }
    expect(parseHash(filtersToHash(emptyFilters(), undefined, null, caseNav)).nav).toEqual(caseNav)
  })

  it("ignores invalid status and trial values", () => {
    const parsed = parseHash("#status=bogus&trial=-2")
    expect(parsed.filters.status).toBe("all")
    expect(parsed.filters.trial).toBeNull()
  })
})
