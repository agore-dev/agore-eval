import { formatScore } from "@/lib/format"
import { cn } from "@/lib/utils"

export function scoreTone(value: number | null): string {
  if (value === null) return "bg-muted-foreground/40"
  if (value >= 0.8) return "bg-status-passed"
  if (value >= 0.5) return "bg-chart-4"
  if (value > 0) return "bg-status-error"
  return "bg-status-failed"
}

export function ScoreBar({
  value,
  showLabel = true,
  className,
}: {
  value: number | null
  showLabel?: boolean
  className?: string
}) {
  const pct = value === null ? 0 : Math.max(0, Math.min(1, value)) * 100
  return (
    <div className={cn("flex min-w-20 items-center gap-2", className)}>
      <div
        className="h-1.5 w-12 shrink-0 overflow-hidden rounded-full bg-muted"
        role="progressbar"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={value === null ? undefined : Math.round(pct)}
        aria-label={value === null ? "No score" : `Score ${formatScore(value)}`}
      >
        <div className={cn("h-full rounded-full transition-all", scoreTone(value))} style={{ width: `${pct}%` }} />
      </div>
      {showLabel && (
        <span className={cn("tabular text-xs font-medium", value === null ? "text-muted-foreground" : "text-foreground")}>
          {formatScore(value)}
        </span>
      )}
    </div>
  )
}
