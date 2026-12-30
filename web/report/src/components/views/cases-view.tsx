import { ArrowRight, ChevronDown, ChevronLeft, ChevronRight, Filter, X } from "lucide-react"
import { Fragment, useMemo, useState } from "react"
import { StatusBadge, StatusDot } from "@/components/status-badge"
import { ScoreBar } from "@/components/score-bar"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { CaseMatrix } from "@/components/case-matrix"
import { buildCaseStats, type CaseStat } from "@/lib/dimensions"
import { formatCost, formatLatency, formatPercent, resultCellLabel, resultScore, shortCellLabel } from "@/lib/format"
import { cn } from "@/lib/utils"
import { ViewHeader } from "@/components/views/view-header"
import type { FilterState, ReportResult } from "@/types/report"

const CASES_PAGE_SIZE = 100

export function CasesView({
  results,
  orderedCells,
  focusCaseId,
  focusCell,
  onFocusCase,
  onApplyFilter,
  onOpenResult,
}: {
  results: ReportResult[]
  orderedCells: string[]
  focusCaseId: string | null
  focusCell: string | null
  onFocusCase: (caseId: string | null, cellLabel: string | null) => void
  onApplyFilter: (patch: Partial<FilterState>) => void
  onOpenResult: (id: string) => void
}) {
  const [sortMode, setSortMode] = useState<"attention" | "alpha">("attention")
  const [casePage, setCasePage] = useState(1)

  const allCaseStats = useMemo(() => buildCaseStats(results), [results])
  const cases = useMemo(() => {
    if (sortMode === "alpha") return allCaseStats
    return [...allCaseStats].sort((a, b) => {
      const da = a.trials - a.skipped > 0 ? a.passRate : 1
      const db = b.trials - b.skipped > 0 ? b.passRate : 1
      return da !== db ? da - db : a.caseId.localeCompare(b.caseId)
    })
  }, [allCaseStats, sortMode])

  const casePageCount = Math.max(1, Math.ceil(cases.length / CASES_PAGE_SIZE))
  const safeCasePage = Math.min(casePage, casePageCount)
  const pagedCases = useMemo(
    () => cases.slice((safeCasePage - 1) * CASES_PAGE_SIZE, safeCasePage * CASES_PAGE_SIZE),
    [cases, safeCasePage],
  )
  const changeSortMode = (mode: "attention" | "alpha") => {
    setSortMode(mode)
    setCasePage(1)
  }

  const focusedStat = focusCaseId ? allCaseStats.find((c) => c.caseId === focusCaseId) ?? null : null
  const focusedTrials = useMemo(() => {
    if (!focusedStat) return []
    return focusCell ? focusedStat.results.filter((r) => resultCellLabel(r) === focusCell) : focusedStat.results
  }, [focusedStat, focusCell])

  const handleMatrixSelect = (caseId: string, cellLabel: string) => {
    const same = focusCaseId === caseId && focusCell === cellLabel
    onFocusCase(same ? null : caseId, same ? null : cellLabel)
    if (!same) {
      window.setTimeout(() => {
        document.getElementById("case-trial-drilldown")?.scrollIntoView({ behavior: "smooth", block: "nearest" })
      }, 50)
    }
  }

  return (
    <div className="space-y-4">
      <ViewHeader
        title="Case Analysis"
        description="Inspect case-by-cell consistency across trials, then drill into a matrix tile or case row to open per-trial evidence."
        actions={
          <div className="flex items-center gap-1 rounded-lg border border-border bg-muted/40 p-0.5">
            <button
              type="button"
              onClick={() => changeSortMode("attention")}
              aria-pressed={sortMode === "attention"}
              className={cn(
                "h-6 rounded-md px-2 text-[11px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-ring",
                sortMode === "attention" ? "bg-card text-foreground shadow-sm" : "text-muted-foreground",
              )}
            >
              Needs attention
            </button>
            <button
              type="button"
              onClick={() => changeSortMode("alpha")}
              aria-pressed={sortMode === "alpha"}
              className={cn(
                "h-6 rounded-md px-2 text-[11px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-ring",
                sortMode === "alpha" ? "bg-card text-foreground shadow-sm" : "text-muted-foreground",
              )}
            >
              Case A–Z
            </button>
          </div>
        }
      />

      <CaseMatrix
        results={results}
        orderedCells={orderedCells}
        activeCaseId={focusCaseId}
        activeCell={focusCell}
        onSelect={handleMatrixSelect}
      />

      {focusCaseId && (
        <Card id="case-trial-drilldown" className="scroll-mt-32 rounded-xl border-primary/30 shadow-none">
          <CardHeader className="flex flex-row flex-wrap items-start justify-between gap-2 space-y-0 pb-2">
            <div>
              <CardTitle className="flex flex-wrap items-center gap-2 text-sm font-semibold">
                Trials: <span className="font-mono">{focusCaseId}</span>
                {focusCell && (
                  <Badge variant="secondary" className="h-5 font-mono text-[10px] font-normal">
                    {shortCellLabel(focusCell)}
                  </Badge>
                )}
              </CardTitle>
              <CardDescription className="text-xs">
                {focusedTrials.length} trials in current slice · click a trial to open full evidence
              </CardDescription>
            </div>
            <div className="flex items-center gap-1.5">
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="h-7 gap-1.5 text-xs"
                onClick={() =>
                  onApplyFilter({ caseId: focusCaseId, cells: focusCell ? [focusCell] : [] })
                }
              >
                <Filter className="size-3.5" />
                Filter report to this slice
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label="Close case trials"
                onClick={() => onFocusCase(null, null)}
              >
                <X className="size-3.5" />
              </Button>
            </div>
          </CardHeader>
          <CardContent>
            {focusedTrials.length === 0 ? (
              <p className="rounded-lg border border-dashed border-border py-6 text-center text-xs text-muted-foreground">
                No trials for this case/cell remain under the current global filters.
              </p>
            ) : (
              <div className="divide-y divide-border/60 rounded-lg border border-border/70">
                {focusedTrials.map((r) => {
                  const signal =
                    r.error?.split("\n")[0] ||
                    r.scores?.find((s) => s.status === "error" || s.label === "fail")?.rationale?.split("\n")[0] ||
                    r.scores?.find((s) => s.rationale)?.rationale?.split("\n")[0] ||
                    "—"
                  return (
                    <button
                      key={r.id}
                      type="button"
                      onClick={() => onOpenResult(r.id)}
                      className="group flex w-full flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2 text-left outline-none transition-colors hover:bg-accent/50 focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring sm:flex-nowrap"
                      aria-label={`Open trial ${r.trial} evidence for ${focusCaseId} on ${r.cell_label}`}
                    >
                      <StatusBadge status={r.status} />
                      <span className="w-44 truncate font-mono text-[11px] text-muted-foreground" title={r.cell_label}>
                        {shortCellLabel(r.cell_label)}
                      </span>
                      <span className="tabular w-12 text-[11px] text-muted-foreground">T{r.trial}</span>
                      <ScoreBar value={resultScore(r)} className="w-28" />
                      <span className="min-w-0 flex-1 truncate font-mono text-[10px] text-muted-foreground" title={signal}>
                        {signal}
                      </span>
                      <span className="tabular text-[10px] text-muted-foreground">{formatLatency(r.usage?.latency_ms ?? 0)}</span>
                      <span className="tabular w-16 text-right text-[10px] text-muted-foreground">{formatCost(r.usage?.cost_usd ?? 0)}</span>
                      <ArrowRight className="size-3.5 text-muted-foreground/50 transition-transform group-hover:translate-x-0.5 group-hover:text-foreground" />
                    </button>
                  )
                })}
              </div>
            )}
          </CardContent>
        </Card>
      )}

      <Card className="rounded-xl border-border/80 shadow-none">
        <CardHeader className="pb-2">
          <CardTitle className="text-sm font-semibold">Case consistency</CardTitle>
          <CardDescription className="text-xs">
            {cases.length} cases in current slice · click a case to reveal its trials
          </CardDescription>
        </CardHeader>
        <CardContent>
          {cases.length === 0 ? (
            <Empty className="min-h-32 border-0">
              <EmptyHeader>
                <EmptyTitle className="text-xs">No cases match the current filters</EmptyTitle>
                <EmptyDescription className="text-xs">Clear or broaden filters to see case-level consistency.</EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <div className="space-y-3">
              <div className="scrollbar-thin overflow-x-auto rounded-lg border border-border/70">
                <Table className="text-xs">
                  <TableHeader className="bg-muted/40">
                    <TableRow className="hover:bg-transparent">
                      <TableHead className="h-8 px-2.5 text-[11px]">Case</TableHead>
                      <TableHead className="h-8 px-2 text-[11px]">Tags</TableHead>
                      <TableHead className="h-8 px-2 text-right text-[11px]">Passed</TableHead>
                      <TableHead className="h-8 px-2 text-right text-[11px]">Pass rate</TableHead>
                      <TableHead className="h-8 px-2 text-[11px]">Mean score</TableHead>
                      <TableHead className="h-8 px-2 text-right text-[11px]">Errors</TableHead>
                      <TableHead className="h-8 px-2 text-right text-[11px]">Cost</TableHead>
                      <TableHead className="h-8 px-2 text-right text-[11px]">Latency</TableHead>
                      <TableHead className="h-8 px-2 text-center text-[11px]">Trial outcomes</TableHead>
                      <TableHead className="h-8 w-10 px-2" />
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {pagedCases.map((c) => (
                      <CaseRow
                        key={c.caseId}
                        stat={c}
                        expanded={focusCaseId === c.caseId && focusCell === null}
                        onToggle={() =>
                          onFocusCase(focusCaseId === c.caseId && focusCell === null ? null : c.caseId, null)
                        }
                        onOpenResult={onOpenResult}
                      />
                    ))}
                  </TableBody>
                </Table>
              </div>
              {cases.length > CASES_PAGE_SIZE && (
                <nav className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground" aria-label="Case list pagination">
                  <span className="tabular" aria-live="polite">
                    Showing {(safeCasePage - 1) * CASES_PAGE_SIZE + 1}–{Math.min(cases.length, safeCasePage * CASES_PAGE_SIZE)} of {cases.length} cases
                  </span>
                  <div className="flex items-center gap-1.5">
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      className="h-7 gap-1 text-xs"
                      disabled={safeCasePage <= 1}
                      onClick={() => setCasePage((p) => Math.max(1, Math.min(casePageCount, p) - 1))}
                      aria-label="Previous case page"
                    >
                      <ChevronLeft className="size-3.5" />
                      Prev
                    </Button>
                    <span className="tabular px-1.5 text-[11px]">
                      Page {safeCasePage} of {casePageCount}
                    </span>
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      className="h-7 gap-1 text-xs"
                      disabled={safeCasePage >= casePageCount}
                      onClick={() => setCasePage((p) => Math.min(casePageCount, Math.max(1, p) + 1))}
                      aria-label="Next case page"
                    >
                      Next
                      <ChevronRight className="size-3.5" />
                    </Button>
                  </div>
                </nav>
              )}
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  )
}

function CaseRow({
  stat,
  expanded,
  onToggle,
  onOpenResult,
}: {
  stat: CaseStat
  expanded: boolean
  onToggle: () => void
  onOpenResult: (id: string) => void
}) {
  const tags = stat.results[0]?.tags ?? []
  return (
    <Fragment>
      <TableRow
        tabIndex={0}
        role="button"
        aria-expanded={expanded}
        aria-label={`${expanded ? "Collapse" : "Expand"} trials for case ${stat.caseId}`}
        className={cn("cursor-pointer outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring", expanded && "bg-muted/30")}
        onClick={onToggle}
        onKeyDown={(e) => {
          if (e.key === "Enter" || e.key === " ") {
            e.preventDefault()
            onToggle()
          }
        }}
      >
        <TableCell className="max-w-56 truncate px-2.5 py-2 font-mono text-[11px] font-medium text-foreground">
          {stat.caseId}
        </TableCell>
        <TableCell className="max-w-36 px-2 py-2">
          <div className="flex flex-wrap gap-1">
            {tags.slice(0, 2).map((t) => (
              <Badge key={t} variant="secondary" className="h-4 px-1 text-[10px] font-normal">
                {t}
              </Badge>
            ))}
          </div>
        </TableCell>
        <TableCell className="tabular px-2 py-2 text-right">
          {stat.passed}/{stat.trials - stat.skipped}
        </TableCell>
        <TableCell className="tabular px-2 py-2 text-right">{formatPercent(stat.passRate)}</TableCell>
        <TableCell className="px-2 py-2">
          <ScoreBar value={stat.meanScore} />
        </TableCell>
        <TableCell className={cn("tabular px-2 py-2 text-right", stat.errors > 0 && "text-status-error")}>
          {stat.errors}
        </TableCell>
        <TableCell className="tabular px-2 py-2 text-right text-muted-foreground">{formatCost(stat.costUsd)}</TableCell>
        <TableCell className="tabular px-2 py-2 text-right text-muted-foreground">{formatLatency(stat.latencyMs)}</TableCell>
        <TableCell className="px-2 py-2">
          <div className="flex items-center justify-center gap-1" aria-hidden="true">
            {stat.results.slice(0, 18).map((r) => (
              <StatusDot key={r.id} status={r.status} className="size-2" />
            ))}
            {stat.results.length > 18 && <span className="text-[10px] text-muted-foreground">+{stat.results.length - 18}</span>}
          </div>
        </TableCell>
        <TableCell className="px-2 py-2">
          <ChevronDown className={cn("ml-auto size-3.5 text-muted-foreground transition-transform", expanded && "rotate-180")} />
        </TableCell>
      </TableRow>
      {expanded && (
        <TableRow className="hover:bg-transparent">
          <TableCell colSpan={10} className="bg-muted/20 p-0">
            <div className="divide-y divide-border/60 border-t border-border/60">
              {stat.results.map((r) => {
                const signal =
                  r.error?.split("\n")[0] ||
                  r.scores?.find((s) => s.status === "error" || s.label === "fail")?.rationale?.split("\n")[0] ||
                  r.scores?.find((s) => s.rationale)?.rationale?.split("\n")[0] ||
                  "—"
                return (
                  <button
                    key={r.id}
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation()
                      onOpenResult(r.id)
                    }}
                    className="flex w-full flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2 text-left outline-none transition-colors hover:bg-accent/50 focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring sm:flex-nowrap"
                    aria-label={`Open trial ${r.trial} evidence for ${stat.caseId} on ${r.cell_label}`}
                  >
                    <StatusBadge status={r.status} />
                    <span className="w-44 truncate font-mono text-[11px] text-muted-foreground" title={r.cell_label}>
                      {shortCellLabel(r.cell_label)}
                    </span>
                    <span className="tabular w-12 text-[11px] text-muted-foreground">T{r.trial}</span>
                    <ScoreBar value={resultScore(r)} className="w-28" />
                    <span className="min-w-0 flex-1 truncate font-mono text-[10px] text-muted-foreground" title={signal}>
                      {signal}
                    </span>
                    <span className="tabular text-[10px] text-muted-foreground">{formatLatency(r.usage?.latency_ms ?? 0)}</span>
                  </button>
                )
              })}
            </div>
          </TableCell>
        </TableRow>
      )}
    </Fragment>
  )
}
