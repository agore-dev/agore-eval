import { ArrowRight, ShieldCheck } from "lucide-react"
import { useMemo } from "react"
import { StatusBadge } from "@/components/status-badge"
import { FailureCausesCard, ScorerBreakdownCard } from "@/components/charts/scorer-and-failures"
import { Badge } from "@/components/ui/badge"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { formatCost, formatLatency, formatPercent, shortCellLabel } from "@/lib/format"
import { sortFailureTrials, type FailureGroup } from "@/lib/metrics"
import { MiniStat, ViewHeader } from "@/components/views/view-header"
import type { ReportResult, ScorerSummary, Totals } from "@/types/report"

export function FailuresView({
  results,
  totals,
  scorers,
  activeScorer,
  onScorerClick,
  onFailureClick,
  onOpenResult,
}: {
  results: ReportResult[]
  totals: Totals
  scorers: Record<string, ScorerSummary>
  activeScorer: string | null
  onScorerClick: (scorer: string) => void
  onFailureClick: (group: FailureGroup) => void
  onOpenResult: (id: string) => void
}) {
  const issues = useMemo(() => sortFailureTrials(results), [results])
  const affectedCases = useMemo(() => new Set(issues.map((r) => r.case_id)).size, [issues])

  return (
    <div className="space-y-4">
      <ViewHeader
        title="Failures & Errors"
        description="Triage non-passing trials by root cause, failing scorer, or runtime error, then open the underlying evidence."
      />

      <div className="grid grid-cols-2 gap-2 md:grid-cols-4">
        <MiniStat label="Failed results" value={String(totals.failed)} tone={totals.failed > 0 ? "failed" : "default"} sub="Grader returned fail" />
        <MiniStat label="Error results" value={String(totals.errors)} tone={totals.errors > 0 ? "error" : "default"} sub="Runtime or scorer error" />
        <MiniStat label="Error rate" value={formatPercent(totals.error_rate)} sub={`${totals.results} total in slice`} />
        <MiniStat label="Affected cases" value={String(affectedCases)} sub={`${issues.length} non-passing trials`} />
      </div>

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        <FailureCausesCard results={results} onFailureClick={onFailureClick} limit={10} className="xl:col-span-7" />
        <ScorerBreakdownCard scorers={scorers} activeScorer={activeScorer} onScorerClick={onScorerClick} className="xl:col-span-5" />
      </div>

      <Card className="rounded-xl border-border/80 shadow-none">
        <CardHeader className="pb-2">
          <CardTitle className="flex items-center gap-2 text-sm font-semibold">
            Non-passing trials
            {issues.length > 0 && (
              <Badge variant="secondary" className="tabular h-4.5 px-1.5 text-[10px]">
                {issues.length}
              </Badge>
            )}
          </CardTitle>
          <CardDescription className="text-xs">Errors listed first, followed by grader failures · click a row to inspect evidence</CardDescription>
        </CardHeader>
        <CardContent>
          {issues.length === 0 ? (
            <Empty className="min-h-40 border border-dashed border-border">
              <EmptyHeader>
                <EmptyMedia variant="icon">
                  <ShieldCheck />
                </EmptyMedia>
                <EmptyTitle className="text-xs">No failures or errors in this slice</EmptyTitle>
                <EmptyDescription className="text-xs">Every non-skipped result passed, or no results match the current filters.</EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <div className="scrollbar-thin overflow-x-auto rounded-lg border border-border/70">
              <Table className="text-xs">
                <TableHeader className="bg-muted/40">
                  <TableRow className="hover:bg-transparent">
                    <TableHead className="h-8 px-2.5 text-[11px]">Status</TableHead>
                    <TableHead className="h-8 px-2 text-[11px]">Case</TableHead>
                    <TableHead className="h-8 px-2 text-[11px]">Cell</TableHead>
                    <TableHead className="h-8 px-2 text-right text-[11px]">Trial</TableHead>
                    <TableHead className="h-8 px-2 text-[11px]">Error / failing rationale</TableHead>
                    <TableHead className="h-8 px-2 text-right text-[11px]">Latency</TableHead>
                    <TableHead className="h-8 px-2 text-right text-[11px]">Cost</TableHead>
                    <TableHead className="h-8 w-10 px-2" />
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {issues.slice(0, 100).map((r) => {
                    const failingScore = r.scores?.find((s) => s.status === "error" || s.label === "fail" || (!s.label && s.value < 0.5))
                    const detail = r.error?.split("\n")[0] || failingScore?.rationale?.split("\n")[0] || "No detail recorded"
                    return (
                      <TableRow
                        key={r.id}
                        tabIndex={0}
                        role="button"
                        aria-label={`Inspect ${r.status} trial ${r.trial} of ${r.case_id}`}
                        className="group cursor-pointer outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
                        onClick={() => onOpenResult(r.id)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter" || e.key === " ") {
                            e.preventDefault()
                            onOpenResult(r.id)
                          }
                        }}
                      >
                        <TableCell className="px-2.5 py-2">
                          <StatusBadge status={r.status} />
                        </TableCell>
                        <TableCell className="max-w-44 truncate px-2 py-2 font-mono text-[11px] font-medium">{r.case_id}</TableCell>
                        <TableCell className="max-w-40 truncate px-2 py-2 font-mono text-[10px] text-muted-foreground" title={r.cell_label}>
                          {shortCellLabel(r.cell_label)}
                        </TableCell>
                        <TableCell className="tabular px-2 py-2 text-right">{r.trial}</TableCell>
                        <TableCell className="max-w-96 truncate px-2 py-2 font-mono text-[10px] text-muted-foreground" title={detail}>
                          {failingScore && !r.error && <span className="mr-1.5 text-foreground/70">[{failingScore.grader_id}]</span>}
                          {detail}
                        </TableCell>
                        <TableCell className="tabular px-2 py-2 text-right text-muted-foreground">
                          {formatLatency(r.usage?.latency_ms ?? 0)}
                        </TableCell>
                        <TableCell className="tabular px-2 py-2 text-right text-muted-foreground">
                          {formatCost(r.usage?.cost_usd ?? 0)}
                        </TableCell>
                        <TableCell className="px-2 py-2">
                          <ArrowRight className="ml-auto size-3.5 text-muted-foreground/50 transition-transform group-hover:translate-x-0.5 group-hover:text-foreground" />
                        </TableCell>
                      </TableRow>
                    )
                  })}
                </TableBody>
              </Table>
              {issues.length > 100 && (
                <p className="border-t border-border bg-muted/30 px-3 py-2 text-center text-[11px] text-muted-foreground">
                  Showing first 100 of {issues.length} non-passing trials. Use Results view or CSV export for the full list.
                </p>
              )}
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
