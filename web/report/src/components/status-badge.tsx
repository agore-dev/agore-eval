import { AlertTriangle, CheckCircle2, CircleDashed, Clock3, XCircle } from "lucide-react"
import { cn } from "@/lib/utils"
import type { ResultStatus } from "@/types/report"

const CONFIG: Record<
  string,
  { label: string; icon: typeof CheckCircle2; className: string; dotClass: string }
> = {
  passed: {
    label: "Passed",
    icon: CheckCircle2,
    className: "border-transparent bg-status-passed-bg text-status-passed",
    dotClass: "bg-status-passed",
  },
  failed: {
    label: "Failed",
    icon: XCircle,
    className: "border-transparent bg-status-failed-bg text-status-failed",
    dotClass: "bg-status-failed",
  },
  error: {
    label: "Error",
    icon: AlertTriangle,
    className: "border-transparent bg-status-error-bg text-status-error",
    dotClass: "bg-status-error",
  },
  skipped: {
    label: "Skipped",
    icon: CircleDashed,
    className: "border-transparent bg-status-skipped-bg text-status-skipped",
    dotClass: "bg-status-skipped",
  },
  running: {
    label: "Running",
    icon: Clock3,
    className: "border-transparent bg-accent text-accent-foreground",
    dotClass: "bg-primary animate-pulse",
  },
  pending: {
    label: "Pending",
    icon: Clock3,
    className: "border-transparent bg-muted text-muted-foreground",
    dotClass: "bg-muted-foreground",
  },
}

export function StatusBadge({
  status,
  showIcon = true,
  className,
}: {
  status: ResultStatus | string
  showIcon?: boolean
  className?: string
}) {
  const cfg = CONFIG[status] ?? CONFIG.pending
  const Icon = cfg.icon
  return (
    <span
      data-status={status}
      className={cn(
        "inline-flex w-fit shrink-0 items-center gap-1 rounded-md px-1.5 py-0.5 text-[11px] font-medium leading-4 whitespace-nowrap",
        cfg.className,
        className,
      )}
    >
      {showIcon ? <Icon className="size-3" aria-hidden="true" /> : <span className={cn("size-1.5 rounded-full", cfg.dotClass)} aria-hidden="true" />}
      {cfg.label}
    </span>
  )
}

export function StatusDot({ status, className }: { status: string; className?: string }) {
  const cfg = CONFIG[status] ?? CONFIG.pending
  return <span title={cfg.label} className={cn("inline-block size-2 shrink-0 rounded-full", cfg.dotClass, className)} aria-label={cfg.label} />
}
