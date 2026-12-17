import type { ReactNode } from "react"

export function ViewHeader({
  title,
  description,
  actions,
}: {
  title: string
  description?: string
  actions?: ReactNode
}) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-2">
      <div className="min-w-0">
        <h2 className="text-base font-semibold tracking-tight text-foreground">{title}</h2>
        {description && <p className="mt-0.5 text-xs leading-relaxed text-muted-foreground">{description}</p>}
      </div>
      {actions && <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div>}
    </div>
  )
}

export function MiniStat({
  label,
  value,
  sub,
  tone,
}: {
  label: string
  value: string
  sub?: string
  tone?: "default" | "failed" | "error" | "passed"
}) {
  return (
    <div className="rounded-lg border border-border/80 bg-card px-3 py-2">
      <div className="text-[10px] font-medium uppercase tracking-wider text-muted-foreground">{label}</div>
      <div
        className={
          tone === "failed"
            ? "tabular mt-0.5 text-base font-semibold text-status-failed"
            : tone === "error"
              ? "tabular mt-0.5 text-base font-semibold text-status-error"
              : tone === "passed"
                ? "tabular mt-0.5 text-base font-semibold text-status-passed"
                : "tabular mt-0.5 text-base font-semibold text-foreground"
        }
      >
        {value}
      </div>
      {sub && <div className="tabular truncate text-[10px] text-muted-foreground">{sub}</div>}
    </div>
  )
}
