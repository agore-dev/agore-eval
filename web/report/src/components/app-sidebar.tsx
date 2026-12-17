import { AlertTriangle, Grid3X3, Layers3, LayoutDashboard, Rows3 } from "lucide-react"
import { AgoreMark } from "@/components/brand-mark"
import { CopyButton } from "@/components/copy-button"
import { Badge } from "@/components/ui/badge"
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet"
import { cn } from "@/lib/utils"
import type { NavigationState, ViewId } from "@/lib/url-state"
import type { Run, Totals } from "@/types/report"

const NAV_ITEMS: { id: ViewId; label: string; icon: typeof LayoutDashboard; hint: string }[] = [
  { id: "overview", label: "Overview", icon: LayoutDashboard, hint: "Run summary and Cell comparison" },
  { id: "dimensions", label: "Dimensions", icon: Layers3, hint: "Drill into agent, model, tag, and scorer groups" },
  { id: "cases", label: "Cases", icon: Grid3X3, hint: "Case × Cell matrix and case consistency" },
  { id: "failures", label: "Failures", icon: AlertTriangle, hint: "Failure and error root causes" },
  { id: "results", label: "Results", icon: Rows3, hint: "All trials with sorting and export" },
]

function SidebarBody({
  nav,
  totals,
  run,
  inDrawer = false,
  onNavigate,
}: {
  nav: NavigationState
  totals: Totals
  run: Run
  inDrawer?: boolean
  onNavigate: (patch: Partial<NavigationState>) => void
}) {
  const issueCount = totals.failed + totals.errors
  const benchmark = run.cells[0]?.benchmark ?? "—"

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex h-13 shrink-0 items-center gap-2 border-b border-sidebar-border px-4">
        <AgoreMark className="size-6" />
        <span className="text-sm font-semibold tracking-tight text-sidebar-foreground">Agore</span>
        <span className="text-sm text-muted-foreground">Eval</span>
        {!inDrawer && (
          <Badge variant="secondary" className="ml-auto h-4.5 px-1.5 text-[9px] font-normal uppercase tracking-wide">
            Report
          </Badge>
        )}
      </div>

      <nav aria-label="Report views" className="scrollbar-thin flex-1 space-y-0.5 overflow-y-auto px-2.5 py-3">
        <p className="px-2 pb-1.5 text-[10px] font-medium uppercase tracking-wider text-muted-foreground">Analyze</p>
        {NAV_ITEMS.map((item) => {
          const active = nav.view === item.id
          const Icon = item.icon
          return (
            <button
              key={item.id}
              type="button"
              onClick={() =>
                onNavigate({
                  view: item.id,
                  group: null,
                  dimCase: null,
                  ...(item.id === "cases" ? {} : { caseId: null, cell: null }),
                })
              }
              aria-current={active ? "page" : undefined}
              title={item.hint}
              className={cn(
                "group flex h-8 w-full items-center gap-2.5 rounded-lg px-2 text-left text-[13px] outline-none transition-colors focus-visible:ring-2 focus-visible:ring-sidebar-ring",
                active
                  ? "bg-sidebar-accent font-medium text-sidebar-accent-foreground"
                  : "text-sidebar-foreground/80 hover:bg-sidebar-accent/60 hover:text-sidebar-foreground",
              )}
            >
              <Icon className={cn("size-4 shrink-0", active ? "text-primary" : "text-muted-foreground")} aria-hidden="true" />
              <span className="flex-1 truncate">{item.label}</span>
              {item.id === "failures" && issueCount > 0 && (
                <span className="tabular rounded bg-status-failed-bg px-1.5 text-[10px] font-medium text-status-failed">
                  {issueCount}
                </span>
              )}
              {item.id === "results" && (
                <span className="tabular text-[10px] text-muted-foreground">{totals.results}</span>
              )}
            </button>
          )
        })}
      </nav>

      <div className="shrink-0 border-t border-sidebar-border p-2.5">
        <button
          type="button"
          onClick={() => onNavigate({ view: "overview" })}
          className="w-full rounded-lg border border-sidebar-border bg-background/60 p-2.5 text-left outline-none transition-colors hover:bg-sidebar-accent/50 focus-visible:ring-2 focus-visible:ring-sidebar-ring"
          aria-label="Open run details in Overview"
        >
          <div className="flex items-center justify-between gap-2">
            <span className="text-[10px] font-medium uppercase tracking-wider text-muted-foreground">Run</span>
            <span className="tabular text-[10px] text-muted-foreground">{run.trials} trials</span>
          </div>
          <p className="mt-1 truncate text-xs font-medium text-foreground" title={run.evaluation}>
            {run.evaluation || "Evaluation"}
          </p>
          <p className="mt-0.5 truncate text-[11px] text-muted-foreground" title={benchmark}>
            {benchmark} · {run.cells.length} cells
          </p>
          <div
            className="mt-1.5 flex items-center gap-0.5 font-mono text-[10px] text-muted-foreground"
            onClick={(e) => e.stopPropagation()}
          >
            <span className="truncate" title={run.id}>
              {run.id}
            </span>
            <CopyButton text={run.id} label="Copy run ID" />
          </div>
        </button>
      </div>
    </div>
  )
}

export function AppSidebar(props: {
  nav: NavigationState
  totals: Totals
  run: Run
  onNavigate: (patch: Partial<NavigationState>) => void
}) {
  return (
    <aside className="sticky top-0 hidden h-screen w-56 shrink-0 border-r border-sidebar-border bg-sidebar lg:block">
      <SidebarBody {...props} />
    </aside>
  )
}

export function MobileNavDrawer({
  open,
  onOpenChange,
  ...props
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  nav: NavigationState
  totals: Totals
  run: Run
  onNavigate: (patch: Partial<NavigationState>) => void
}) {
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent side="left" className="w-72 max-w-[85vw] gap-0 border-sidebar-border bg-sidebar p-0 data-[side=left]:w-72">
        <SheetHeader className="sr-only">
          <SheetTitle>Report navigation</SheetTitle>
          <SheetDescription>Switch between report views</SheetDescription>
        </SheetHeader>
        <SidebarBody
          {...props}
          inDrawer
          onNavigate={(patch) => {
            props.onNavigate(patch)
            onOpenChange(false)
          }}
        />
      </SheetContent>
    </Sheet>
  )
}
