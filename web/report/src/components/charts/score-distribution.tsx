import { useMemo } from "react"
import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import {
  ChartContainer,
  ChartLegend,
  ChartLegendContent,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from "@/components/ui/chart"
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty"
import { BarChart3 } from "lucide-react"
import { buildScoreHistogram, type HistogramBin } from "@/lib/metrics"
import type { ReportResult } from "@/types/report"

const chartConfig = {
  passed: { label: "Passed", color: "var(--status-passed)" },
  failed: { label: "Failed", color: "var(--status-failed)" },
  error: { label: "Error", color: "var(--status-error)" },
  skipped: { label: "Skipped", color: "var(--status-skipped)" },
} satisfies ChartConfig

interface SegmentShapeProps {
  x?: number
  y?: number
  width?: number
  height?: number
  fill?: string
  value?: number | string | [number, number]
  payload?: HistogramBin
}

export function ScoreDistribution({
  results,
  activeRange,
  onSelectRange,
}: {
  results: ReportResult[]
  activeRange: [number, number] | null
  onSelectRange: (range: [number, number] | null) => void
}) {
  const bins = useMemo(() => buildScoreHistogram(results, 10), [results])
  const hasScores = bins.some((b) => b.total > 0)

  const selectBin = (bin: HistogramBin) => {
    const same = activeRange && activeRange[0] === bin.min && activeRange[1] === bin.max
    onSelectRange(same ? null : [bin.min, bin.max])
  }

  return (
    <Card className="rounded-xl border-border/80 shadow-none">
      <CardHeader className="pb-2">
        <CardTitle className="text-sm font-semibold">Score Distribution</CardTitle>
        <CardDescription className="text-xs">
          Mean result score in 10-point bins · click or press Enter/Space on a bin to filter
        </CardDescription>
      </CardHeader>
      <CardContent>
        {!hasScores ? (
          <Empty className="min-h-44 border-0 p-4">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <BarChart3 />
              </EmptyMedia>
              <EmptyTitle className="text-xs">No scored results</EmptyTitle>
              <EmptyDescription className="text-xs">
                Scores appear once graders produce non-skipped values.
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <ChartContainer
            config={chartConfig}
            className="h-[210px] w-full aspect-auto"
            initialDimension={{ width: 400, height: 210 }}
          >
            <BarChart accessibilityLayer data={bins} margin={{ top: 8, right: 4, bottom: 0, left: -18 }}>
              <CartesianGrid vertical={false} strokeDasharray="3 3" />
              <XAxis
                dataKey="label"
                tickLine={false}
                axisLine={false}
                tickMargin={6}
                interval={1}
                className="text-[10px] tabular-nums"
              />
              <YAxis allowDecimals={false} tickLine={false} axisLine={false} tickMargin={4} className="text-[10px]" />
              <ChartTooltip
                cursor={{ fill: "var(--muted)", opacity: 0.5 }}
                content={<ChartTooltipContent indicator="dot" />}
              />
              <ChartLegend content={<ChartLegendContent className="flex-wrap gap-3 text-[11px]" />} />
              {(Object.keys(chartConfig) as (keyof typeof chartConfig)[]).map((key, idx, arr) => (
                <Bar
                  key={key}
                  dataKey={key}
                  stackId="score"
                  fill={`var(--color-${key})`}
                  radius={idx === arr.length - 1 ? [3, 3, 0, 0] : 0}
                  maxBarSize={30}
                  shape={(props: SegmentShapeProps) => {
                    const { x = 0, y = 0, width = 0, height = 0, fill, payload, value } = props
                    const numericValue = Array.isArray(value) ? value[1] : Number(value)
                    if (!payload || numericValue <= 0 || height <= 0) return <g />
                    const isActive = activeRange && activeRange[0] === payload.min && activeRange[1] === payload.max
                    return (
                      <rect
                        x={x}
                        y={y}
                        width={width}
                        height={height}
                        rx={idx === arr.length - 1 ? 3 : 0}
                        fill={fill}
                        tabIndex={0}
                        role="button"
                        aria-pressed={Boolean(isActive)}
                        aria-label={`Filter score range ${payload.label}: ${payload.total} results`}
                        className="cursor-pointer outline-none transition-opacity hover:opacity-85 focus-visible:stroke-ring focus-visible:stroke-2"
                        onClick={() => selectBin(payload)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter" || e.key === " ") {
                            e.preventDefault()
                            selectBin(payload)
                          }
                        }}
                      />
                    )
                  }}
                />
              ))}
            </BarChart>
          </ChartContainer>
        )}
      </CardContent>
    </Card>
  )
}
