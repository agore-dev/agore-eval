import { CheckCircle2, ChevronDown, Clock3 } from "lucide-react"
import { useState } from "react"
import { CopyButton } from "@/components/copy-button"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card } from "@/components/ui/card"
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible"
import { formatDuration, formatTimestamp } from "@/lib/format"
import { cn } from "@/lib/utils"
import type { ReportPayload } from "@/types/report"

/** Compact run summary card for Overview; full metadata expands on demand. */
export function RunInfoCard({ payload }: { payload: ReportPayload }) {
  const [open, setOpen] = useState(false)
  const { run, total } = payload
  const running = !run.finished_at
  const benchmark = run.cells[0]?.benchmark ?? "—"

  return (
    <Collapsible open={open} onOpenChange={setOpen}>
      <Card className="gap-0 rounded-xl border-border/80 p-0 shadow-none">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3">
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="truncate text-base font-semibold tracking-tight text-foreground">
                {run.evaluation || "Evaluation report"}
              </h1>
              {run.version && (
                <Badge variant="secondary" className="h-4.5 px-1.5 font-mono text-[10px] font-normal">
                  v{run.version}
                </Badge>
              )}
              <span className="inline-flex items-center gap-1 text-[11px] text-muted-foreground">
                {running ? (
                  <>
                    <Clock3 className="size-3 animate-pulse text-status-error" /> Running
                  </>
                ) : (
                  <>
                    <CheckCircle2 className="size-3 text-status-passed" /> Completed in {formatDuration(run.started_at, run.finished_at)}
                  </>
                )}
              </span>
            </div>
            {run.description && (
              <p className={cn("mt-1 text-xs leading-relaxed text-muted-foreground", !open && "line-clamp-1")}>
                {run.description}
              </p>
            )}
          </div>
          <div className="flex shrink-0 items-center gap-3 text-xs text-muted-foreground">
            <span className="hidden sm:inline">
              <span className="font-medium text-foreground">{benchmark}</span> · {run.trials} trials · {run.cells.length} cells
            </span>
            <CollapsibleTrigger
              render={
                <Button type="button" variant="ghost" size="sm" className="h-7 gap-1 px-2 text-xs text-muted-foreground" aria-label={open ? "Hide run metadata" : "Show run metadata"} />
              }
            >
              {open ? "Hide details" : "Run details"}
              <ChevronDown className={cn("size-3.5 transition-transform", open && "rotate-180")} />
            </CollapsibleTrigger>
          </div>
        </div>

        <CollapsibleContent>
          <dl className="grid grid-cols-1 gap-x-6 gap-y-2.5 border-t border-border/70 bg-muted/20 px-4 py-3 text-xs sm:grid-cols-2 xl:grid-cols-3">
            <MetaItem label="Run ID" value={run.id} mono copyable />
            <MetaItem label="Benchmark" value={benchmark} />
            <MetaItem label="Results / Trials" value={`${total.results} results · ${run.trials} trials · ${run.cells.length} cells`} />
            <MetaItem label="Started" value={formatTimestamp(run.started_at)} title={run.started_at} />
            <MetaItem label="Finished" value={run.finished_at ? formatTimestamp(run.finished_at) : "running"} title={run.finished_at} />
            <MetaItem label="Duration" value={formatDuration(run.started_at, run.finished_at)} />
            {total.cache && (
              <MetaItem
                label="Cache"
                value={`${total.cache.rollouts_hit}/${total.cache.rollouts_total} rollouts hit · saved $${total.cache.saved_cost_usd.toFixed(4)}`}
                title={`Cache: ${total.cache.rollouts_hit}/${total.cache.rollouts_total} rollouts hit, ${total.cache.scores_hit} scores hit, saved $${total.cache.saved_cost_usd.toFixed(4)} and ${total.cache.saved_latency_ms} ms`}
              />
            )}
            {run.config_hash && <MetaItem label="Config hash" value={run.config_hash} mono copyable />}
            {run.source && <MetaItem label="Definition" value={run.source} mono />}
          </dl>
        </CollapsibleContent>
      </Card>
    </Collapsible>
  )
}

function MetaItem({
  label,
  value,
  title,
  mono,
  copyable,
}: {
  label: string
  value: string
  title?: string
  mono?: boolean
  copyable?: boolean
}) {
  return (
    <div className="min-w-0">
      <dt className="text-[10px] font-medium uppercase tracking-wider text-muted-foreground">{label}</dt>
      <dd className="mt-0.5 flex items-center gap-1 text-foreground/90" title={title ?? value}>
        <span className={cn("truncate", mono && "font-mono text-[11px]")}>{value}</span>
        {copyable && <CopyButton text={value} label={`Copy ${label}`} />}
      </dd>
    </div>
  )
}
