import { useMemo, useState } from "react"
import { Bar, BarChart, CartesianGrid, LabelList, XAxis, YAxis } from "recharts"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from "@/components/ui/chart"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { formatCost, formatLatency, formatPercent, formatScore, shortCellLabel } from "@/lib/format"
import { metricLabel, metricValue } from "@/lib/metrics"
import { cn } from "@/lib/utils"
import type { CellSummary, ScorerSummary, Totals } from "@/types/report"

type CompareMetric = "pass_rate" | "mean_score" | "pass_at_k" | "cost_usd" | "latency_ms"

const METRIC_OPTIONS: { value: CompareMetric; label: string; isPercent: boolean }[] = [
  { value: "pass_rate", label: "Pass rate", isPercent: true },
  { value: "mean_score", label: "Mean score (0–100)", isPercent: false },
  { value: "pass_at_k", label: "pass@k (ceiling)", isPercent: true },
  { value: "cost_usd", label: "Total cost (USD)", isPercent: false },
  { value: "latency_ms", label: "Avg latency (ms)", isPercent: false },
]

const chartConfig = {
  value: { label: "Value", color: "var(--chart-1)" },
} satisfies ChartConfig

interface CellBarShapeProps {
  x?: number
  y?: number
  width?: number
  height?: number
  fill?: string
  payload?: { cellLabel: string; value: number }
}

export function CellComparison({
  cells,
  total,
  totalScorers,
  metrics,
  selectedCell,
  onCellClick,
}: {
  cells: CellSummary[]
  total: Totals
  totalScorers?: Record<string, ScorerSummary>
  metrics: string[]
  selectedCell: string | null
  onCellClick: (cellLabel: string) => void
}) {
  const [metric, setMetric] = useState<CompareMetric>("pass_rate")
  const opt = METRIC_OPTIONS.find((m) => m.value === metric)!

  const data = useMemo(
    () =>
      cells.map((c) => ({
        cellLabel: c.label,
        shortLabel: shortCellLabel(c.label) || "default",
        value:
          metric === "mean_score"
            ? c.totals.mean_score * 100
            : metric === "pass_rate" || metric === "pass_at_k"
              ? c.totals[metric] * 100
              : c.totals[metric],
        results: c.totals.results,
      })),
    [cells, metric],
  )

  const formatTick = (v: number) => {
    if (opt.isPercent) return `${v}%`
    if (metric === "mean_score") return String(Math.round(v))
    if (metric === "cost_usd") return formatCost(v)
    return formatLatency(v)
  }

  const formatValue = (v: number) => {
    if (metric === "pass_rate" || metric === "pass_at_k") return formatPercent(v / 100)
    if (metric === "mean_score") return formatScore(v / 100)
    if (metric === "cost_usd") return formatCost(v)
    return formatLatency(v)
  }

  const maxVal = Math.max(1, ...data.map((d) => d.value))

  return (
    <Card className="rounded-xl border-border/80 shadow-none">
      <CardHeader className="flex flex-row flex-wrap items-start justify-between gap-2 space-y-0 pb-2">
        <div>
          <CardTitle className="text-sm font-semibold">Cell Comparison</CardTitle>
          <CardDescription className="text-xs">
            Click or focus a bar or row (Enter/Space) to slice every view by cell
          </CardDescription>
        </div>
        <Select
          value={metric}
          items={METRIC_OPTIONS.map((m) => ({ value: m.value, label: m.label }))}
          onValueChange={(v) => setMetric(v as CompareMetric)}
        >
          <SelectTrigger size="sm" className="h-7 w-44 text-xs" aria-label="Comparison metric">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {METRIC_OPTIONS.map((m) => (
              <SelectItem key={m.value} value={m.value} className="text-xs">
                {m.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </CardHeader>
      <CardContent className="space-y-4">
        {cells.length === 0 ? (
          <p className="py-8 text-center text-xs text-muted-foreground">No evaluation cells match the current filters.</p>
        ) : (
          <ChartContainer
            config={chartConfig}
            className="h-[190px] w-full aspect-auto"
            initialDimension={{ width: 560, height: 190 }}
          >
            <BarChart
              accessibilityLayer
              data={data}
              layout="vertical"
              margin={{ top: 4, right: 52, bottom: 4, left: 8 }}
              barCategoryGap="24%"
            >
              <CartesianGrid horizontal={false} strokeDasharray="3 3" />
              <XAxis
                type="number"
                domain={opt.isPercent || metric === "mean_score" ? [0, 100] : [0, maxVal * 1.08]}
                tickLine={false}
                axisLine={false}
                tickMargin={6}
                tickFormatter={formatTick}
              />
              <YAxis
                type="category"
                dataKey="shortLabel"
                width={132}
                tickLine={false}
                axisLine={false}
                tickMargin={8}
                className="font-mono text-[11px]"
              />
              <ChartTooltip
                cursor={false}
                content={
                  <ChartTooltipContent
                    hideLabel
                    formatter={(value, _name, item) => (
                      <div className="flex min-w-44 items-center justify-between gap-4 text-xs">
                        <span className="font-mono text-foreground">{item.payload.cellLabel}</span>
                        <span className="tabular font-semibold">{formatValue(Number(value))}</span>
                      </div>
                    )}
                  />
                }
              />
              <Bar
                dataKey="value"
                fill="var(--color-value)"
                maxBarSize={22}
                minPointSize={3}
                shape={(props: CellBarShapeProps) => {
                  const { x = 0, y = 0, width = 0, height = 0, fill, payload } = props
                  if (height <= 0 || !payload) return <g />
                  return (
                    <rect
                      x={x}
                      y={y}
                      width={Math.max(width, 3)}
                      height={height}
                      rx={4}
                      fill={fill}
                      tabIndex={0}
                      role="button"
                      aria-label={`Filter by cell ${payload.cellLabel}: ${formatValue(payload.value)}`}
                      className="cursor-pointer outline-none transition-opacity hover:opacity-85 focus-visible:stroke-ring focus-visible:stroke-2"
                      onClick={() => onCellClick(payload.cellLabel)}
                      onKeyDown={(e) => {
                        if (e.key === "Enter" || e.key === " ") {
                          e.preventDefault()
                          onCellClick(payload.cellLabel)
                        }
                      }}
                    />
                  )
                }}
              >
                <LabelList
                  dataKey="value"
                  position="right"
                  formatter={(v) => formatValue(Number(v))}
                  className="fill-foreground text-[11px] font-medium tabular-nums"
                />
              </Bar>
            </BarChart>
          </ChartContainer>
        )}

        <div className="scrollbar-thin overflow-x-auto rounded-lg border border-border/70">
          <Table className="text-xs">
            <caption className="sr-only">Cell metric Matrix for the current filtered slice</caption>
            <TableHeader className="bg-muted/40">
              <TableRow className="hover:bg-transparent">
                <TableHead className="h-8 px-2.5 text-[11px]">Cell</TableHead>
                <TableHead className="h-8 px-2 text-right text-[11px]">Results</TableHead>
                {metrics.map((m) => (
                  <TableHead key={m} className="h-8 px-2 text-right text-[11px] whitespace-nowrap">
                    {metricLabel(m)}
                  </TableHead>
                ))}
              </TableRow>
            </TableHeader>
            <TableBody>
              {cells.map((c) => {
                const active = selectedCell === c.label
                return (
                  <TableRow
                    key={c.label}
                    data-state={active ? "selected" : undefined}
                    tabIndex={0}
                    role="button"
                    aria-pressed={active}
                    aria-label={`Filter by cell ${c.label}`}
                    className={cn(
                      "cursor-pointer outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
                      active && "bg-accent/70 hover:bg-accent",
                    )}
                    onClick={() => onCellClick(c.label)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter" || e.key === " ") {
                        e.preventDefault()
                        onCellClick(c.label)
                      }
                    }}
                  >
                    <TableCell className="max-w-56 truncate px-2.5 py-2 font-mono text-[11px]" title={c.label}>
                      {c.label}
                    </TableCell>
                    <TableCell className="tabular px-2 py-2 text-right">{c.totals.results}</TableCell>
                    {metrics.map((m) => (
                      <TableCell key={m} className="tabular px-2 py-2 text-right whitespace-nowrap">
                        {metricValue(m, c.totals, c.scorers)}
                      </TableCell>
                    ))}
                  </TableRow>
                )
              })}
              <TableRow className="border-t border-border bg-muted/30 font-medium hover:bg-muted/40">
                <TableCell className="px-2.5 py-2 text-[11px]">Total</TableCell>
                <TableCell className="tabular px-2 py-2 text-right">{total.results}</TableCell>
                {metrics.map((m) => (
                  <TableCell key={m} className="tabular px-2 py-2 text-right whitespace-nowrap">
                    {metricValue(m, total, totalScorers ?? total.scorers)}
                  </TableCell>
                ))}
              </TableRow>
            </TableBody>
          </Table>
        </div>
      </CardContent>
    </Card>
  )
}
