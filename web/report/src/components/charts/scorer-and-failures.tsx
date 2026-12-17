import { AlertTriangle, ChevronRight, XCircle } from "lucide-react"
import { useMemo } from "react"
import { Badge } from "@/components/ui/badge"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { ScoreBar } from "@/components/score-bar"
import { formatPercent } from "@/lib/format"
import { buildFailureGroups, type FailureGroup } from "@/lib/metrics"
import { cn } from "@/lib/utils"
import type { ReportResult, ScorerSummary } from "@/types/report"

export function ScorerBreakdownCard({
  scorers,
  activeScorer,
  onScorerClick,
  className,
}: {
  scorers: Record<string, ScorerSummary>
  activeScorer: string | null
  onScorerClick: (scorerId: string) => void
  className?: string
}) {
  const scorerList = useMemo(
    () =>
      Object.entries(scorers)
        .map(([id, s]) => ({ id, ...s }))
        .sort((a, b) => a.mean - b.mean),
    [scorers],
  )

  return (
    <Card className={cn("rounded-xl border-border/80 shadow-none", className)}>
      <CardHeader className="pb-2">
        <CardTitle className="text-sm font-semibold">Scorer Breakdown</CardTitle>
        <CardDescription className="text-xs">Weighted mean across active checks · click to slice</CardDescription>
      </CardHeader>
      <CardContent className="space-y-1">
        {scorerList.length === 0 ? (
          <p className="py-4 text-center text-xs text-muted-foreground">No scorer summaries in this slice.</p>
        ) : (
          scorerList.map((s) => (
            <button
              key={s.id}
              type="button"
              onClick={() => onScorerClick(s.id)}
              aria-pressed={activeScorer === s.id}
              className={cn(
                "group flex w-full items-center gap-3 rounded-lg px-2 py-1.5 text-left transition-colors outline-none hover:bg-muted/70 focus-visible:ring-2 focus-visible:ring-ring",
                activeScorer === s.id && "bg-accent hover:bg-accent",
              )}
            >
              <div className="min-w-0 flex-1">
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate font-mono text-xs font-medium text-foreground">{s.id}</span>
                  <span className="tabular text-[11px] text-muted-foreground">{formatPercent(s.pass_rate)} pass</span>
                </div>
                <div className="mt-1 flex items-center gap-2">
                  <ScoreBar value={s.mean} className="flex-1" />
                  <span className="text-[10px] text-muted-foreground">{s.count} checks</span>
                  {s.errors > 0 && (
                    <Badge variant="outline" className="h-4 border-status-error/30 bg-status-error-bg px-1 text-[10px] text-status-error">
                      {s.errors} err
                    </Badge>
                  )}
                </div>
              </div>
              <ChevronRight className="size-3.5 shrink-0 text-muted-foreground/50 transition-transform group-hover:translate-x-0.5" />
            </button>
          ))
        )}
      </CardContent>
    </Card>
  )
}

export function FailureCausesCard({
  results,
  onFailureClick,
  limit = 6,
  className,
}: {
  results: ReportResult[]
  onFailureClick: (group: FailureGroup) => void
  limit?: number
  className?: string
}) {
  const failures = useMemo(() => buildFailureGroups(results, limit), [results, limit])

  return (
    <Card className={cn("rounded-xl border-border/80 shadow-none", className)}>
      <CardHeader className="pb-2">
        <CardTitle className="text-sm font-semibold">Top Failure & Error Causes</CardTitle>
        <CardDescription className="text-xs">Grouped by error message and failing rationale · click to filter</CardDescription>
      </CardHeader>
      <CardContent className="space-y-1">
        {failures.length === 0 ? (
          <p className="py-6 text-center text-xs text-muted-foreground">No failures or errors in the current slice.</p>
        ) : (
          failures.map((f) => (
            <button
              key={f.key}
              type="button"
              onClick={() => onFailureClick(f)}
              className="group flex w-full items-start gap-2 rounded-lg px-2 py-1.5 text-left transition-colors outline-none hover:bg-muted/70 focus-visible:ring-2 focus-visible:ring-ring"
              title={`Filter to: ${f.sample}`}
            >
              {f.kind === "error" ? (
                <AlertTriangle className="mt-0.5 size-3.5 shrink-0 text-status-error" />
              ) : (
                <XCircle className="mt-0.5 size-3.5 shrink-0 text-status-failed" />
              )}
              <span className="line-clamp-2 flex-1 font-mono text-[11px] leading-relaxed text-foreground/85">
                {f.sample}
              </span>
              <Badge variant="secondary" className="tabular h-5 shrink-0 px-1.5 text-[10px]">
                {f.count}
              </Badge>
            </button>
          ))
        )}
      </CardContent>
    </Card>
  )
}
