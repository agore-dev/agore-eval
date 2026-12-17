import { Grid3X3 } from "lucide-react"
import { useMemo, useState } from "react"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty"
import { formatScore, shortCellLabel } from "@/lib/format"
import { buildCaseMatrix, type MatrixCell } from "@/lib/metrics"
import { cn } from "@/lib/utils"
import type { ReportResult } from "@/types/report"

function tileTone(mc: MatrixCell): string {
  if (mc.trials > 0 && mc.skipped === mc.trials) {
    return "border-status-skipped/25 bg-status-skipped-bg text-status-skipped"
  }
  if (mc.errors > 0 && mc.passed === 0 && mc.scoredCount === 0) {
    return "border-status-error/30 bg-status-error-bg text-status-error"
  }
  if (mc.passRate >= 0.999 && mc.errors === 0) {
    return "border-status-passed/30 bg-status-passed-bg text-status-passed"
  }
  if (mc.passRate <= 0 && mc.errors === 0) {
    return "border-status-failed/25 bg-status-failed-bg text-status-failed"
  }
  if (mc.errors > 0) {
    return "border-status-error/35 bg-status-error-bg/70 text-status-error"
  }
  return "border-chart-4/40 bg-chart-4/15 text-foreground"
}

export function CaseMatrix({
  results,
  orderedCells,
  activeCaseId,
  activeCell,
  onSelect,
}: {
  results: ReportResult[]
  orderedCells: string[]
  activeCaseId: string | null
  activeCell: string | null
  onSelect: (caseId: string, cellLabel: string) => void
}) {
  const [sortMode, setSortMode] = useState<"attention" | "alpha">("attention")
  const matrix = useMemo(() => buildCaseMatrix(results, orderedCells), [results, orderedCells])

  const sortedCases = useMemo(() => {
    if (sortMode === "alpha") return matrix.cases
    return [...matrix.cases].sort((a, b) => {
      const diff = (matrix.caseAttention.get(a) ?? 1) - (matrix.caseAttention.get(b) ?? 1)
      return diff !== 0 ? diff : a.localeCompare(b)
    })
  }, [matrix, sortMode])

  return (
    <Card className="rounded-xl border-border/80 shadow-none">
      <CardHeader className="flex flex-row flex-wrap items-start justify-between gap-2 space-y-0 pb-3">
        <div>
          <CardTitle className="flex items-center gap-2 text-sm font-semibold">
            <Grid3X3 className="size-4 text-muted-foreground" />
            Case × Cell Matrix
          </CardTitle>
          <CardDescription className="text-xs">
            Trial consistency (passed/total) and mean score · click a tile to drill into its trials
          </CardDescription>
        </div>
        <div className="flex items-center gap-1 rounded-lg border border-border bg-muted/40 p-0.5">
          <Button
            type="button"
            variant={sortMode === "attention" ? "secondary" : "ghost"}
            size="xs"
            onClick={() => setSortMode("attention")}
            aria-pressed={sortMode === "attention"}
            className="h-6 text-[11px]"
          >
            Needs attention
          </Button>
          <Button
            type="button"
            variant={sortMode === "alpha" ? "secondary" : "ghost"}
            size="xs"
            onClick={() => setSortMode("alpha")}
            aria-pressed={sortMode === "alpha"}
            className="h-6 text-[11px]"
          >
            Case A–Z
          </Button>
        </div>
      </CardHeader>
      <CardContent>
        {sortedCases.length === 0 || matrix.cells.length === 0 ? (
          <Empty className="min-h-32 border-0">
            <EmptyHeader>
              <EmptyTitle className="text-xs">No matrix data</EmptyTitle>
              <EmptyDescription className="text-xs">Adjust or clear filters to populate the case matrix.</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <div className="scrollbar-thin overflow-x-auto rounded-lg border border-border/70">
            <table className="w-full border-collapse text-xs">
              <caption className="sr-only">Case by Cell pass rate and score Matrix</caption>
              <thead>
                <tr className="border-b border-border bg-muted/40">
                  <th scope="col" className="sticky left-0 z-10 min-w-44 bg-muted/95 px-3 py-2 text-left text-[11px] font-medium text-muted-foreground backdrop-blur-sm">
                    Case
                  </th>
                  {matrix.cells.map((c) => (
                    <th
                      key={c}
                      scope="col"
                      title={c}
                      className={cn(
                        "min-w-32 px-2 py-2 text-center font-mono text-[11px] font-medium text-muted-foreground",
                        activeCell === c && "bg-accent text-accent-foreground",
                      )}
                    >
                      {shortCellLabel(c)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {sortedCases.map((caseId) => (
                  <tr key={caseId} className="border-b border-border/60 last:border-0">
                    <th
                      scope="row"
                      className={cn(
                        "sticky left-0 z-10 max-w-64 truncate bg-card px-3 py-1.5 text-left font-mono text-[11px] font-medium text-foreground",
                        activeCaseId === caseId && "bg-accent text-accent-foreground",
                      )}
                      title={caseId}
                    >
                      {caseId}
                    </th>
                    {matrix.cells.map((cl) => {
                      const mc = matrix.byCase.get(caseId)?.get(cl)
                      if (!mc || mc.trials === 0) {
                        return (
                          <td key={cl} className="px-1.5 py-1.5 text-center">
                            <div className="rounded-md border border-dashed border-border/60 py-1.5 text-[11px] text-muted-foreground/50">
                              —
                            </div>
                          </td>
                        )
                      }
                      const selected = activeCaseId === caseId && activeCell === cl
                      const nonSkipped = mc.trials - mc.skipped
                      return (
                        <td key={cl} className="px-1.5 py-1.5">
                          <button
                            type="button"
                            onClick={() => onSelect(caseId, cl)}
                            aria-label={`${caseId} on ${cl}: ${mc.passed}/${nonSkipped} passed, ${mc.errors} errors, mean score ${formatScore(mc.meanScore)}`}
                            aria-pressed={selected}
                            className={cn(
                              "flex w-full items-baseline justify-center gap-1.5 rounded-md border px-2 py-1.5 transition-all outline-none hover:brightness-95 focus-visible:ring-2 focus-visible:ring-ring dark:hover:brightness-110",
                              tileTone(mc),
                              selected && "ring-2 ring-primary ring-offset-1 ring-offset-background",
                            )}
                          >
                            <span className="tabular text-xs font-semibold">
                              {mc.skipped === mc.trials
                                ? "skip"
                                : mc.scoredCount === 0 && mc.errors > 0
                                  ? "err"
                                  : formatScore(mc.meanScore)}
                            </span>
                            <span className="tabular text-[10px] opacity-80">
                              {mc.passed}/{nonSkipped}
                              {mc.errors > 0 && ` · ${mc.errors}e`}
                            </span>
                          </button>
                        </td>
                      )
                    })}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        <div className="mt-2.5 flex flex-wrap items-center gap-3 text-[10px] text-muted-foreground">
          <span className="inline-flex items-center gap-1"><span className="size-2 rounded-sm bg-status-passed" /> All trials passed</span>
          <span className="inline-flex items-center gap-1"><span className="size-2 rounded-sm bg-chart-4" /> Flaky / partial</span>
          <span className="inline-flex items-center gap-1"><span className="size-2 rounded-sm bg-status-failed" /> All trials failed</span>
          <span className="inline-flex items-center gap-1"><span className="size-2 rounded-sm bg-status-error" /> Runtime error</span>
          <span className="ml-auto">Score is the mean of active checks (0–100)</span>
        </div>
      </CardContent>
    </Card>
  )
}
