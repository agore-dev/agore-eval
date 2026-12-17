import { Info } from "lucide-react"
import { useMemo } from "react"
import { Card } from "@/components/ui/card"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { formatCost, formatLatency, formatPercent, formatScore } from "@/lib/format"
import { cn } from "@/lib/utils"
import type { ReportResult, StatusFilter, Totals } from "@/types/report"

function percentile(sorted: number[], p: number): number {
  if (sorted.length === 0) return 0
  const idx = Math.min(sorted.length - 1, Math.max(0, Math.ceil((p / 100) * sorted.length) - 1))
  return sorted[idx]
}

export function KpiCards({
  totals,
  baseline,
  results,
  filtered,
  maxTrial,
  onStatusClick,
}: {
  totals: Totals
  baseline: Totals
  results: ReportResult[]
  filtered: boolean
  maxTrial: number
  onStatusClick: (status: StatusFilter) => void
}) {
  const latency = useMemo(() => {
    const arr = results.map((r) => r.usage?.latency_ms ?? 0).sort((a, b) => a - b)
    return { p50: percentile(arr, 50), p95: percentile(arr, 95) }
  }, [results])

  const judgeCost = useMemo(
    () => results.reduce((sum, r) => sum + (r.usage?.judge_cost_usd ?? 0), 0),
    [results],
  )
  const scoredChecks = useMemo(
    () =>
      results.reduce(
        (n, r) => n + (r.scores ?? []).filter((s) => s.status !== "skipped" && s.status !== "pending").length,
        0,
      ),
    [results],
  )

  const statusSegments = [
    { key: "passed" as const, count: totals.passed, cls: "bg-status-passed" },
    { key: "failed" as const, count: totals.failed, cls: "bg-status-failed" },
    { key: "error" as const, count: totals.errors, cls: "bg-status-error" },
    { key: "skipped" as const, count: totals.skipped, cls: "bg-status-skipped" },
  ]

  return (
    <section aria-label="Key metrics" className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
      <KpiCard
        label="Pass rate"
        info="Passed / (results − skipped). Errors count in the denominator, matching report.aggregate."
        value={formatPercent(totals.pass_rate)}
        delta={filtered ? `vs ${formatPercent(baseline.pass_rate)} run` : `${totals.passed} of ${totals.results - totals.skipped} non-skipped`}
        deltaTone={filtered ? (totals.pass_rate >= baseline.pass_rate ? "good" : "bad") : "muted"}
      >
        <div className="flex h-1.5 w-full overflow-hidden rounded-full bg-muted" aria-hidden="true">
          {statusSegments.map((s) =>
            s.count > 0 ? (
              <div
                key={s.key}
                className={cn("h-full", s.cls)}
                style={{ width: `${(s.count / Math.max(1, totals.results)) * 100}%` }}
              />
            ) : null,
          )}
        </div>
      </KpiCard>

      <KpiCard
        label="Mean score"
        info="Average of all non-skipped, non-pending scorer values (0–100), weighted by check count."
        value={formatScore(totals.mean_score)}
        delta={filtered ? `vs ${formatScore(baseline.mean_score)} run` : `across ${scoredChecks} scored checks`}
        deltaTone={filtered ? (totals.mean_score >= baseline.mean_score ? "good" : "bad") : "muted"}
      >
        <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted" aria-hidden="true">
          <div
            className="h-full rounded-full bg-primary transition-all"
            style={{ width: `${Math.max(0, Math.min(100, totals.mean_score * 100))}%` }}
          />
        </div>
      </KpiCard>

      <KpiCard
        label={`pass@${Math.max(1, maxTrial)} / pass^${Math.max(1, maxTrial)}`}
        info="Unbiased combinatorial estimators grouped by (cell, case): probability at least one trial passes vs all k trials pass."
        value={formatPercent(totals.pass_at_k)}
        delta={`pass^${Math.max(1, maxTrial)} ${formatPercent(totals.pass_hat_k)} · ceiling vs consistency`}
      >
        <div className="flex h-1.5 w-full gap-0.5 overflow-hidden rounded-full bg-muted" aria-hidden="true">
          <div className="h-full bg-chart-1 transition-all" style={{ width: `${totals.pass_at_k * 100}%` }} />
          <div className="h-full bg-chart-2 transition-all" style={{ width: `${totals.pass_hat_k * 100}%` }} />
        </div>
      </KpiCard>

      <KpiCard
        label="Results"
        value={String(totals.results)}
        delta={`${totals.errors} errors · ${totals.skipped} skipped`}
        info="Click a status below to filter the entire dashboard."
      >
        <div className="flex flex-wrap gap-x-2 gap-y-0.5 text-[10px] tabular">
          {statusSegments.map((s) => (
            <button
              key={s.key}
              type="button"
              onClick={() => onStatusClick(s.key)}
              className="inline-flex items-center gap-1 rounded-sm text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring"
              aria-label={`Filter by ${s.key}: ${s.count}`}
            >
              <span className={cn("size-1.5 rounded-full", s.cls)} />
              {s.count}
            </button>
          ))}
        </div>
      </KpiCard>

      <KpiCard
        label="Total cost"
        info="Sum of Usage.CostUSD, which already includes LLM judge cost. Judge cost is shown for reference only, never added twice."
        value={formatCost(totals.cost_usd)}
        delta={
          judgeCost > 0
            ? `incl. ${formatCost(judgeCost)} judge · avg ${formatCost(totals.results ? totals.cost_usd / totals.results : 0)}`
            : `avg ${formatCost(totals.results ? totals.cost_usd / totals.results : 0)} / result`
        }
      >
        <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted" aria-hidden="true">
          <div
            className="h-full rounded-full bg-chart-4"
            style={{ width: `${baseline.cost_usd > 0 ? Math.min(100, (totals.cost_usd / baseline.cost_usd) * 100) : 0}%` }}
          />
        </div>
      </KpiCard>

      <KpiCard
        label="Avg latency"
        info="Mean latency across all results (including skipped), matching Go integer-ms aggregation."
        value={formatLatency(totals.latency_ms)}
        delta={`p50 ${formatLatency(latency.p50)} · p95 ${formatLatency(latency.p95)}`}
      >
        <div className="flex h-1.5 w-full items-center gap-0.5" aria-hidden="true">
          <div className="h-1.5 rounded-full bg-chart-3" style={{ width: `${totals.latency_ms > 0 ? Math.min(70, (latency.p50 / Math.max(totals.latency_ms, latency.p95, 1)) * 100) : 0}%` }} />
          <div className="h-1.5 flex-1 rounded-full bg-chart-3/30" />
        </div>
      </KpiCard>
    </section>
  )
}

function KpiCard({
  label,
  info,
  value,
  delta,
  deltaTone = "muted",
  children,
}: {
  label: string
  info?: string
  value: string
  delta?: string
  deltaTone?: "muted" | "good" | "bad"
  children?: React.ReactNode
}) {
  return (
    <Card className="gap-0 rounded-xl border-border/80 p-3.5 shadow-none transition-colors hover:border-border">
      <div className="flex items-center justify-between gap-1">
        <span className="text-[11px] font-medium uppercase tracking-wider text-muted-foreground">{label}</span>
        {info && (
          <Tooltip>
            <TooltipTrigger
              render={
                <button type="button" className="rounded-sm text-muted-foreground/70 outline-none hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring" aria-label={`About ${label}`} />
              }
            >
              <Info className="size-3" />
            </TooltipTrigger>
            <TooltipContent className="max-w-64 text-xs leading-relaxed">{info}</TooltipContent>
          </Tooltip>
        )}
      </div>
      <div className="tabular mt-1.5 text-2xl font-semibold tracking-tight text-foreground">{value}</div>
      {delta && (
        <p
          className={cn(
            "tabular mt-1 truncate text-[11px]",
            deltaTone === "good" && "text-status-passed",
            deltaTone === "bad" && "text-status-failed",
            deltaTone === "muted" && "text-muted-foreground",
          )}
          title={delta}
        >
          {delta}
        </p>
      )}
      {children && <div className="mt-2.5">{children}</div>}
    </Card>
  )
}
