import { ArrowLeft, ArrowRight, Filter, Info, Layers3 } from "lucide-react"
import { useMemo, useState } from "react"
import { StatusBadge } from "@/components/status-badge"
import { ScoreBar } from "@/components/score-bar"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import {
  DIMENSIONS,
  buildDimensionGroups,
  dimensionEmptyMessage,
  dimensionToFilterPatch,
  dimensionValues,
  type DimensionGroupStat,
  type DimensionKey,
} from "@/lib/dimensions"
import {
  formatCost,
  formatLatency,
  formatPercent,
  formatScore,
  formatTokens,
  resultScore,
  shortCellLabel,
} from "@/lib/format"
import type { NavigationState } from "@/lib/url-state"
import { cn } from "@/lib/utils"
import { MiniStat, ViewHeader } from "@/components/views/view-header"
import type { FilterState, ReportResult } from "@/types/report"

type RankMetric = "pass_rate" | "mean_score" | "errors" | "cost_usd" | "latency_ms"

const RANK_METRICS: { value: RankMetric; label: string }[] = [
  { value: "pass_rate", label: "Pass rate" },
  { value: "mean_score", label: "Mean score" },
  { value: "errors", label: "Errors" },
  { value: "cost_usd", label: "Cost (USD)" },
  { value: "latency_ms", label: "Avg latency" },
]

export function DimensionsView({
  results,
  orderedCellLabels,
  nav,
  hasActiveFilters,
  onNavigate,
  onApplyFilter,
  onOpenResult,
}: {
  results: ReportResult[]
  orderedCellLabels: string[]
  nav: NavigationState
  hasActiveFilters: boolean
  onNavigate: (patch: Partial<NavigationState>) => void
  onApplyFilter: (patch: Partial<FilterState>) => void
  onOpenResult: (id: string) => void
}) {
  const [metric, setMetric] = useState<RankMetric>("pass_rate")

  const counts = useMemo(() => {
    const map = {} as Record<DimensionKey, number>
    for (const d of DIMENSIONS) map[d.key] = dimensionValues(results, d.key).length
    return map
  }, [results])

  // URL, selected tab, and body always reflect the same axis; empty axes show their own empty state.
  const activeDim = nav.dimension
  const dimMeta = DIMENSIONS.find((d) => d.key === activeDim)!

  const groups = useMemo(
    () => buildDimensionGroups(results, activeDim, orderedCellLabels),
    [results, activeDim, orderedCellLabels],
  )
  const selectedGroup = nav.group !== null ? groups.find((g) => g.value === nav.group) ?? null : null
  const selectedCase = nav.dimCase && selectedGroup ? selectedGroup.cases.find((c) => c.caseId === nav.dimCase) ?? null : null

  return (
    <div className="space-y-4">
      <ViewHeader
        title="Dimension Explorer"
        description="Rank groups by quality, reliability, and cost, then drill from a group into its cells, cases, and trial evidence."
        actions={
          <Select
            value={metric}
            items={RANK_METRICS.map((m) => ({ value: m.value, label: `Rank by ${m.label}` }))}
            onValueChange={(v) => setMetric(v as RankMetric)}
          >
            <SelectTrigger size="sm" className="h-7 w-40 text-xs" aria-label="Rank groups by metric">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {RANK_METRICS.map((m) => (
                <SelectItem key={m.value} value={m.value} className="text-xs">
                  Rank by {m.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        }
      />

      <div
        role="tablist"
        aria-label="Dimension axis"
        className="scrollbar-thin flex gap-1 overflow-x-auto rounded-lg border border-border bg-muted/40 p-1"
      >
        {DIMENSIONS.map((d) => {
          const active = activeDim === d.key
          const count = counts[d.key]
          return (
            <button
              key={d.key}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => {
                if (activeDim === d.key && nav.group === null && nav.dimCase === null) return
                onNavigate({ view: "dimensions", dimension: d.key, group: null, dimCase: null })
              }}
              className={cn(
                "inline-flex h-7 shrink-0 items-center gap-1.5 rounded-md px-2.5 text-xs font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring",
                active ? "bg-card text-foreground shadow-sm" : "text-muted-foreground hover:text-foreground",
              )}
            >
              {d.label}
              <span className={cn("tabular text-[10px]", count === 0 ? "text-muted-foreground/50" : "text-muted-foreground")}>
                {count}
              </span>
            </button>
          )
        })}
      </div>

      {results.length === 0 ? (
        <Empty className="min-h-64 rounded-xl border border-dashed border-border bg-card">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <Layers3 />
            </EmptyMedia>
            <EmptyTitle>No results in the current slice</EmptyTitle>
            <EmptyDescription>Clear or broaden global filters to explore dimension groups.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : nav.group !== null && !selectedGroup ? (
        <Empty className="min-h-64 rounded-xl border border-dashed border-border bg-card">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <Info />
            </EmptyMedia>
            <EmptyTitle>Group “{nav.group}” is not in this slice</EmptyTitle>
            <EmptyDescription>
              The selected {dimMeta.label.toLowerCase()} group has no results under the current global filters.
            </EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <Button type="button" variant="outline" size="sm" onClick={() => onNavigate({ group: null, dimCase: null })}>
              <ArrowLeft className="size-3.5" />
              Back to all {dimMeta.label.toLowerCase()}s
            </Button>
          </EmptyContent>
        </Empty>
      ) : selectedGroup && selectedCase ? (
        <CaseTrialDrilldown
          group={selectedGroup}
          caseId={selectedCase.caseId}
          dimLabel={dimMeta.label}
          onBack={() => onNavigate({ dimCase: null })}
          onOpenResult={onOpenResult}
        />
      ) : selectedGroup ? (
        <GroupDrilldown
          group={selectedGroup}
          dimLabel={dimMeta.label}
          onBack={() => onNavigate({ group: null, dimCase: null })}
          onSelectCase={(caseId) => onNavigate({ dimCase: caseId })}
          onApplyFilter={() => onApplyFilter(dimensionToFilterPatch(activeDim, selectedGroup.value))}
          onOpenCell={(cellLabel) => onApplyFilter({ cells: [cellLabel] })}
        />
      ) : counts[activeDim] === 0 ? (
        <Empty className="min-h-64 rounded-xl border border-dashed border-border bg-card">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <Layers3 />
            </EmptyMedia>
            <EmptyTitle>No {dimMeta.label.toLowerCase()} data</EmptyTitle>
            <EmptyDescription>{dimensionEmptyMessage(activeDim, hasActiveFilters)}</EmptyDescription>
          </EmptyHeader>
          {hasActiveFilters && (
            <EmptyContent>
              <p className="text-xs text-muted-foreground">Use Reset in the filter bar to restore the full run.</p>
            </EmptyContent>
          )}
        </Empty>
      ) : (
        <GroupRanking
          dimLabel={dimMeta.label}
          description={dimMeta.description}
          groups={groups}
          metric={metric}
          onSelect={(value) => onNavigate({ group: value, dimCase: null })}
        />
      )}
    </div>
  )
}

function metricNumber(g: DimensionGroupStat, metric: RankMetric): number {
  switch (metric) {
    case "pass_rate":
      return g.totals.pass_rate * 100
    case "mean_score":
      return g.totals.mean_score * 100
    case "errors":
      return g.totals.errors
    case "cost_usd":
      return g.totals.cost_usd
    case "latency_ms":
      return g.totals.latency_ms
  }
}

function formatMetric(v: number, metric: RankMetric): string {
  switch (metric) {
    case "pass_rate":
      return formatPercent(v / 100)
    case "mean_score":
      return formatScore(v / 100)
    case "errors":
      return String(v)
    case "cost_usd":
      return formatCost(v)
    case "latency_ms":
      return formatLatency(v)
  }
}

function GroupRanking({
  dimLabel,
  description,
  groups,
  metric,
  onSelect,
}: {
  dimLabel: string
  description: string
  groups: DimensionGroupStat[]
  metric: RankMetric
  onSelect: (value: string) => void
}) {
  const maxVal = Math.max(1e-9, ...groups.map((g) => metricNumber(g, metric)))
  const sorted = useMemo(
    () => [...groups].sort((a, b) => metricNumber(b, metric) - metricNumber(a, metric) || b.totals.results - a.totals.results),
    [groups, metric],
  )

  return (
    <Card className="rounded-xl border-border/80 shadow-none">
      <CardHeader className="pb-3">
        <CardTitle className="text-sm font-semibold">{dimLabel} ranking</CardTitle>
        <CardDescription className="text-xs">
          {description} · {groups.length} {groups.length === 1 ? "group" : "groups"} in current slice
        </CardDescription>
        {groups.length === 1 && (
          <p className="flex items-center gap-1.5 rounded-md bg-muted/50 px-2.5 py-1.5 text-[11px] text-muted-foreground">
            <Info className="size-3.5 shrink-0" />
            Only one {dimLabel.toLowerCase()} value is present in this slice. Drill in to inspect its cells, cases, and trials.
          </p>
        )}
      </CardHeader>
      <CardContent>
        <div className="scrollbar-thin overflow-x-auto rounded-lg border border-border/70">
          <Table>
            <TableHeader className="bg-muted/40">
              <TableRow className="hover:bg-transparent">
                <TableHead className="h-8 px-2.5 text-[11px]">{dimLabel}</TableHead>
                <TableHead className="h-8 px-2 text-right text-[11px]">Results</TableHead>
                <TableHead className="h-8 px-2 text-right text-[11px]">Status mix</TableHead>
                <TableHead className="h-8 px-2 text-right text-[11px]">Pass rate</TableHead>
                <TableHead className="h-8 px-2 text-right text-[11px]">Mean score</TableHead>
                <TableHead className="h-8 px-2 text-right text-[11px]">Errors</TableHead>
                <TableHead className="h-8 px-2 text-right text-[11px]">Cost</TableHead>
                <TableHead className="h-8 px-2 text-right text-[11px]">Latency</TableHead>
                <TableHead className="h-8 min-w-36 px-2.5 text-[11px]">
                  <span className="sr-only">Relative {RANK_METRICS.find((m) => m.value === metric)?.label}</span>
                </TableHead>
                <TableHead className="h-8 w-10 px-2" />
              </TableRow>
            </TableHeader>
            <TableBody>
              {sorted.map((g) => {
                const val = metricNumber(g, metric)
                const pct = (val / maxVal) * 100
                return (
                  <TableRow
                    key={g.value}
                    tabIndex={0}
                    role="button"
                    aria-label={`Drill into ${dimLabel} ${g.label}: ${g.totals.results} results, pass rate ${formatPercent(g.totals.pass_rate)}`}
                    className="group cursor-pointer outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
                    onClick={() => onSelect(g.value)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter" || e.key === " ") {
                        e.preventDefault()
                        onSelect(g.value)
                      }
                    }}
                  >
                    <TableCell className="max-w-52 truncate px-2.5 py-2 font-mono text-xs font-medium text-foreground">
                      {g.label}
                    </TableCell>
                    <TableCell className="tabular px-2 py-2 text-right text-xs">{g.totals.results}</TableCell>
                    <TableCell className="px-2 py-2">
                      <StatusMixBar
                        passed={g.totals.passed}
                        failed={g.totals.failed}
                        errors={g.totals.errors}
                        skipped={g.totals.skipped}
                      />
                    </TableCell>
                    <TableCell className="tabular px-2 py-2 text-right text-xs font-medium">
                      {formatPercent(g.totals.pass_rate)}
                    </TableCell>
                    <TableCell className="tabular px-2 py-2 text-right text-xs">{formatScore(g.totals.mean_score)}</TableCell>
                    <TableCell
                      className={cn(
                        "tabular px-2 py-2 text-right text-xs",
                        g.totals.errors > 0 ? "font-medium text-status-error" : "text-muted-foreground",
                      )}
                    >
                      {g.totals.errors}
                    </TableCell>
                    <TableCell className="tabular px-2 py-2 text-right text-xs text-muted-foreground">
                      {formatCost(g.totals.cost_usd)}
                    </TableCell>
                    <TableCell className="tabular px-2 py-2 text-right text-xs text-muted-foreground">
                      {formatLatency(g.totals.latency_ms)}
                    </TableCell>
                    <TableCell className="px-2.5 py-2">
                      <div className="flex items-center gap-2">
                        <div className="h-2 w-16 shrink-0 overflow-hidden rounded-full bg-muted sm:w-24">
                          <div
                            className={cn(
                              "h-full rounded-full",
                              metric === "errors" ? "bg-status-error" : metric === "cost_usd" ? "bg-chart-4" : "bg-primary",
                            )}
                            style={{ width: `${Math.max(val > 0 ? 2 : 0, pct)}%` }}
                          />
                        </div>
                        <span className="tabular text-[11px] font-medium">{formatMetric(val, metric)}</span>
                      </div>
                    </TableCell>
                    <TableCell className="px-2 py-2 text-right">
                      <ArrowRight className="ml-auto size-3.5 text-muted-foreground/50 transition-transform group-hover:translate-x-0.5 group-hover:text-foreground" />
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        </div>
      </CardContent>
    </Card>
  )
}

function StatusMixBar({
  passed,
  failed,
  errors,
  skipped,
}: {
  passed: number
  failed: number
  errors: number
  skipped: number
}) {
  const total = Math.max(1, passed + failed + errors + skipped)
  return (
    <div className="ml-auto flex h-2 w-20 overflow-hidden rounded-full bg-muted" aria-hidden="true">
      {passed > 0 && <div className="h-full bg-status-passed" style={{ width: `${(passed / total) * 100}%` }} />}
      {failed > 0 && <div className="h-full bg-status-failed" style={{ width: `${(failed / total) * 100}%` }} />}
      {errors > 0 && <div className="h-full bg-status-error" style={{ width: `${(errors / total) * 100}%` }} />}
      {skipped > 0 && <div className="h-full bg-status-skipped" style={{ width: `${(skipped / total) * 100}%` }} />}
    </div>
  )
}

function GroupDrilldown({
  group,
  dimLabel,
  onBack,
  onSelectCase,
  onApplyFilter,
  onOpenCell,
}: {
  group: DimensionGroupStat
  dimLabel: string
  onBack: () => void
  onSelectCase: (caseId: string) => void
  onApplyFilter: () => void
  onOpenCell: (cellLabel: string) => void
}) {
  const t = group.totals
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <Button type="button" variant="outline" size="sm" onClick={onBack} className="h-7 gap-1 text-xs">
            <ArrowLeft className="size-3.5" />
            All {dimLabel.toLowerCase()}s
          </Button>
          <h3 className="truncate text-sm font-semibold text-foreground">
            <span className="font-normal text-muted-foreground">{dimLabel}:</span>{" "}
            <span className="font-mono">{group.label}</span>
          </h3>
        </div>
        <Button type="button" variant="outline" size="sm" onClick={onApplyFilter} className="h-7 gap-1.5 text-xs">
          <Filter className="size-3.5" />
          Filter report to this group
        </Button>
      </div>

      <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 xl:grid-cols-6">
        <MiniStat label="Results" value={String(t.results)} sub={`${t.passed} passed · ${t.skipped} skipped`} />
        <MiniStat label="Pass rate" value={formatPercent(t.pass_rate)} tone={t.pass_rate >= 0.5 ? "passed" : "failed"} />
        <MiniStat label="Mean score" value={formatScore(t.mean_score)} />
        <MiniStat label="pass@k / pass^k" value={formatPercent(t.pass_at_k)} sub={`pass^k ${formatPercent(t.pass_hat_k)}`} />
        <MiniStat label="Errors" value={String(t.errors)} tone={t.errors > 0 ? "error" : "default"} sub={formatPercent(t.error_rate)} />
        <MiniStat label="Cost / Latency" value={formatCost(t.cost_usd)} sub={formatLatency(t.latency_ms)} />
      </div>

      <Card className="rounded-xl border-border/80 shadow-none">
        <CardHeader className="pb-2">
          <CardTitle className="text-sm font-semibold">Cells in {group.label}</CardTitle>
          <CardDescription className="text-xs">Click a cell to filter the report to that cell</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="scrollbar-thin overflow-x-auto rounded-lg border border-border/70">
            <Table className="text-xs">
              <TableHeader className="bg-muted/40">
                <TableRow className="hover:bg-transparent">
                  <TableHead className="h-8 px-2.5 text-[11px]">Cell</TableHead>
                  <TableHead className="h-8 px-2 text-right text-[11px]">Results</TableHead>
                  <TableHead className="h-8 px-2 text-right text-[11px]">Pass rate</TableHead>
                  <TableHead className="h-8 px-2 text-right text-[11px]">Mean score</TableHead>
                  <TableHead className="h-8 px-2 text-right text-[11px]">Errors</TableHead>
                  <TableHead className="h-8 px-2 text-right text-[11px]">Cost</TableHead>
                  <TableHead className="h-8 px-2 text-right text-[11px]">Latency</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {group.cells.map((c) => (
                  <TableRow
                    key={c.label}
                    tabIndex={0}
                    role="button"
                    aria-label={`Filter report to cell ${c.label}`}
                    className="cursor-pointer outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
                    onClick={() => onOpenCell(c.label)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter" || e.key === " ") {
                        e.preventDefault()
                        onOpenCell(c.label)
                      }
                    }}
                  >
                    <TableCell className="px-2.5 py-2 font-mono text-[11px]">{c.label}</TableCell>
                    <TableCell className="tabular px-2 py-2 text-right">{c.totals.results}</TableCell>
                    <TableCell className="tabular px-2 py-2 text-right">{formatPercent(c.totals.pass_rate)}</TableCell>
                    <TableCell className="tabular px-2 py-2 text-right">{formatScore(c.totals.mean_score)}</TableCell>
                    <TableCell className="tabular px-2 py-2 text-right">{c.totals.errors}</TableCell>
                    <TableCell className="tabular px-2 py-2 text-right">{formatCost(c.totals.cost_usd)}</TableCell>
                    <TableCell className="tabular px-2 py-2 text-right">{formatLatency(c.totals.latency_ms)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        </CardContent>
      </Card>

      <Card className="rounded-xl border-border/80 shadow-none">
        <CardHeader className="pb-2">
          <CardTitle className="text-sm font-semibold">Cases in {group.label}</CardTitle>
          <CardDescription className="text-xs">Select a case to inspect its trials and open evidence</CardDescription>
        </CardHeader>
        <CardContent>
          <CaseTable cases={group.cases} onSelectCase={onSelectCase} />
        </CardContent>
      </Card>
    </div>
  )
}

function CaseTable({
  cases,
  onSelectCase,
}: {
  cases: DimensionGroupStat["cases"]
  onSelectCase: (caseId: string) => void
}) {
  return (
    <div className="scrollbar-thin overflow-x-auto rounded-lg border border-border/70">
      <Table className="text-xs">
        <TableHeader className="bg-muted/40">
          <TableRow className="hover:bg-transparent">
            <TableHead className="h-8 px-2.5 text-[11px]">Case</TableHead>
            <TableHead className="h-8 px-2 text-right text-[11px]">Trials</TableHead>
            <TableHead className="h-8 px-2 text-right text-[11px]">Passed</TableHead>
            <TableHead className="h-8 px-2 text-right text-[11px]">Pass rate</TableHead>
            <TableHead className="h-8 px-2 text-right text-[11px]">Mean score</TableHead>
            <TableHead className="h-8 px-2 text-right text-[11px]">Errors</TableHead>
            <TableHead className="h-8 px-2 text-right text-[11px]">Cost</TableHead>
            <TableHead className="h-8 px-2 text-right text-[11px]">Latency</TableHead>
            <TableHead className="h-8 w-10 px-2" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {cases.map((c) => (
            <TableRow
              key={c.caseId}
              tabIndex={0}
              role="button"
              aria-label={`Inspect trials of case ${c.caseId}: ${c.passed}/${c.trials - c.skipped} passed`}
              className="group cursor-pointer outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
              onClick={() => onSelectCase(c.caseId)}
              onKeyDown={(e) => {
                if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault()
                  onSelectCase(c.caseId)
                }
              }}
            >
              <TableCell className="max-w-56 truncate px-2.5 py-2 font-mono text-[11px] font-medium text-foreground">
                {c.caseId}
              </TableCell>
              <TableCell className="tabular px-2 py-2 text-right">{c.trials}</TableCell>
              <TableCell className="tabular px-2 py-2 text-right">
                {c.passed}/{c.trials - c.skipped}
              </TableCell>
              <TableCell className="tabular px-2 py-2 text-right">{formatPercent(c.passRate)}</TableCell>
              <TableCell className="px-2 py-2">
                <ScoreBar value={c.meanScore} />
              </TableCell>
              <TableCell className={cn("tabular px-2 py-2 text-right", c.errors > 0 && "text-status-error")}>
                {c.errors}
              </TableCell>
              <TableCell className="tabular px-2 py-2 text-right text-muted-foreground">{formatCost(c.costUsd)}</TableCell>
              <TableCell className="tabular px-2 py-2 text-right text-muted-foreground">{formatLatency(c.latencyMs)}</TableCell>
              <TableCell className="px-2 py-2">
                <ArrowRight className="ml-auto size-3.5 text-muted-foreground/50 transition-transform group-hover:translate-x-0.5 group-hover:text-foreground" />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

function CaseTrialDrilldown({
  group,
  caseId,
  dimLabel,
  onBack,
  onOpenResult,
}: {
  group: DimensionGroupStat
  caseId: string
  dimLabel: string
  onBack: () => void
  onOpenResult: (id: string) => void
}) {
  const stat = group.cases.find((c) => c.caseId === caseId)!
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <Button type="button" variant="outline" size="sm" onClick={onBack} className="h-7 gap-1 text-xs">
            <ArrowLeft className="size-3.5" />
            {group.label}
          </Button>
          <h3 className="truncate text-sm font-semibold text-foreground">
            <span className="font-normal text-muted-foreground">{dimLabel}:</span>{" "}
            <span className="font-mono text-xs">{group.label}</span>
            <span className="mx-1.5 text-muted-foreground">/</span>
            <span className="font-mono">{caseId}</span>
          </h3>
        </div>
        <Badge variant="secondary" className="tabular h-5 text-[10px]">
          {stat.trials} trials · {stat.passed} passed · {stat.failed} failed · {stat.errors} errors
        </Badge>
      </div>

      <Card className="rounded-xl border-border/80 shadow-none">
        <CardHeader className="pb-2">
          <CardTitle className="text-sm font-semibold">Trial evidence</CardTitle>
          <CardDescription className="text-xs">
            Click a trial to open its full Input, Output, Scores, Turns, Tools, and Workspace Diff
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="scrollbar-thin overflow-x-auto rounded-lg border border-border/70">
            <Table className="text-xs">
              <TableHeader className="bg-muted/40">
                <TableRow className="hover:bg-transparent">
                  <TableHead className="h-8 px-2.5 text-[11px]">Status</TableHead>
                  <TableHead className="h-8 px-2 text-[11px]">Cell</TableHead>
                  <TableHead className="h-8 px-2 text-right text-[11px]">Trial</TableHead>
                  <TableHead className="h-8 px-2 text-[11px]">Score</TableHead>
                  <TableHead className="h-8 px-2 text-[11px]">Primary signal</TableHead>
                  <TableHead className="h-8 px-2 text-right text-[11px]">Latency</TableHead>
                  <TableHead className="h-8 px-2 text-right text-[11px]">Cost</TableHead>
                  <TableHead className="h-8 px-2 text-right text-[11px]">Tokens</TableHead>
                  <TableHead className="h-8 w-10 px-2" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {stat.results.map((r) => {
                  const primary =
                    r.error?.split("\n")[0] ||
                    r.scores?.find((s) => s.rationale && s.status !== "skipped")?.rationale?.split("\n")[0] ||
                    "—"
                  return (
                    <TableRow
                      key={r.id}
                      tabIndex={0}
                      role="button"
                      aria-label={`Open evidence for ${r.case_id} ${shortCellLabel(r.cell_label)} trial ${r.trial}`}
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
                      <TableCell className="max-w-44 truncate px-2 py-2 font-mono text-[11px] text-muted-foreground" title={r.cell_label}>
                        {shortCellLabel(r.cell_label)}
                      </TableCell>
                      <TableCell className="tabular px-2 py-2 text-right">{r.trial}</TableCell>
                      <TableCell className="px-2 py-2">
                        <ScoreBar value={resultScore(r)} />
                      </TableCell>
                      <TableCell className="max-w-64 truncate px-2 py-2 font-mono text-[10px] text-muted-foreground" title={primary}>
                        {primary}
                      </TableCell>
                      <TableCell className="tabular px-2 py-2 text-right text-muted-foreground">
                        {formatLatency(r.usage?.latency_ms ?? 0)}
                      </TableCell>
                      <TableCell className="tabular px-2 py-2 text-right text-muted-foreground">
                        {formatCost(r.usage?.cost_usd ?? 0)}
                      </TableCell>
                      <TableCell className="tabular px-2 py-2 text-right text-[11px] text-muted-foreground whitespace-nowrap">
                        {formatTokens(r.usage?.input_tokens ?? 0)}/{formatTokens(r.usage?.output_tokens ?? 0)}
                      </TableCell>
                      <TableCell className="px-2 py-2">
                        <ArrowRight className="ml-auto size-3.5 text-muted-foreground/50 transition-transform group-hover:translate-x-0.5 group-hover:text-foreground" />
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
