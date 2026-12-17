import { CheckCircle2, ChevronRight, Clock3, Download, FileUp, Moon, PanelLeft, RotateCcw, Sun } from "lucide-react"
import { useRef } from "react"
import { AgoreMark } from "@/components/brand-mark"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { formatDuration } from "@/lib/format"
import type { NavigationState } from "@/lib/url-state"
import { DIMENSIONS } from "@/lib/dimensions"
import type { ThemeMode } from "@/hooks/use-theme"
import type { ReportPayload } from "@/types/report"

const VIEW_LABELS: Record<NavigationState["view"], string> = {
  overview: "Overview",
  dimensions: "Dimensions",
  cases: "Cases",
  failures: "Failures",
  results: "Results",
}

export function ReportHeader({
  payload,
  nav,
  isFiltered,
  onOpenMobileNav,
  onNavigate,
  onExportCsv,
  onOpenFiles,
  onResetEmbedded,
  showResetEmbedded,
  themeMode,
  onToggleTheme,
}: {
  payload: ReportPayload
  nav: NavigationState
  isFiltered: boolean
  onOpenMobileNav: () => void
  onNavigate: (patch: Partial<NavigationState>) => void
  onExportCsv: () => void
  onOpenFiles: (files: FileList) => void
  onResetEmbedded: () => void
  showResetEmbedded: boolean
  themeMode: ThemeMode
  onToggleTheme: () => void
}) {
  const fileInputRef = useRef<HTMLInputElement>(null)
  const { run, total } = payload
  const running = !run.finished_at
  const dimLabel = DIMENSIONS.find((d) => d.key === nav.dimension)?.label ?? nav.dimension

  return (
    <header className="sticky top-0 z-40 border-b border-border/80 bg-background/90 backdrop-blur-md supports-backdrop-filter:bg-background/80">
      <div className="flex h-13 items-center gap-2 px-4 md:px-6">
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          onClick={onOpenMobileNav}
          className="shrink-0 lg:hidden"
          aria-label="Open navigation menu"
        >
          <PanelLeft className="size-4" />
        </Button>
        <AgoreMark className="size-5 shrink-0 lg:hidden" />

        <nav aria-label="Breadcrumb" className="flex min-w-0 flex-1 items-center gap-1 text-sm">
          <button
            type="button"
            onClick={() => onNavigate({ view: "overview", group: null, dimCase: null })}
            className="max-w-40 truncate rounded-sm font-medium text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring sm:max-w-64"
            title={run.evaluation || "Evaluation report"}
          >
            {run.evaluation || "Evaluation report"}
          </button>
          <ChevronRight className="size-3.5 shrink-0 text-muted-foreground/60" aria-hidden="true" />
          {nav.view === "dimensions" && nav.group ? (
            <>
              <button
                type="button"
                onClick={() => onNavigate({ view: "dimensions", dimension: nav.dimension, group: null, dimCase: null })}
                className="shrink-0 rounded-sm text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
              >
                {dimLabel}
              </button>
              <ChevronRight className="size-3.5 shrink-0 text-muted-foreground/60" aria-hidden="true" />
              {nav.dimCase ? (
                <>
                  <button
                    type="button"
                    onClick={() => onNavigate({ view: "dimensions", dimCase: null })}
                    className="max-w-32 truncate rounded-sm font-mono text-xs text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
                  >
                    {nav.group}
                  </button>
                  <ChevronRight className="size-3.5 shrink-0 text-muted-foreground/60" aria-hidden="true" />
                  <span className="truncate font-mono text-xs font-medium text-foreground" aria-current="page">
                    {nav.dimCase}
                  </span>
                </>
              ) : (
                <span className="truncate font-mono text-xs font-medium text-foreground" aria-current="page">
                  {nav.group}
                </span>
              )}
            </>
          ) : nav.view === "cases" && nav.caseId ? (
            <>
              <button
                type="button"
                onClick={() => onNavigate({ view: "cases", caseId: null, cell: null })}
                className="shrink-0 rounded-sm text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
              >
                Cases
              </button>
              <ChevronRight className="size-3.5 shrink-0 text-muted-foreground/60" aria-hidden="true" />
              <span className="truncate font-mono text-xs font-medium text-foreground" aria-current="page">
                {nav.caseId}
              </span>
            </>
          ) : (
            <span className="truncate font-medium text-foreground" aria-current="page">
              {VIEW_LABELS[nav.view]}
              {nav.view === "dimensions" && (
                <span className="ml-1.5 font-normal text-muted-foreground">· {dimLabel}</span>
              )}
            </span>
          )}
          {isFiltered && (
            <Badge variant="outline" className="ml-1.5 hidden h-5 shrink-0 border-primary/30 bg-accent px-1.5 text-[10px] text-accent-foreground md:inline-flex">
              Filtered
            </Badge>
          )}
        </nav>

        <div className="flex shrink-0 items-center gap-1">
          <span
            className="mr-1 hidden items-center gap-1.5 text-xs text-muted-foreground xl:inline-flex"
            title={`${total.passed} passed, ${total.failed} failed, ${total.errors} errors, ${total.skipped} skipped`}
          >
            {running ? (
              <>
                <Clock3 className="size-3.5 animate-pulse text-status-error" />
                Running
              </>
            ) : (
              <>
                <CheckCircle2 className="size-3.5 text-status-passed" />
                {formatDuration(run.started_at, run.finished_at)}
              </>
            )}
          </span>

          {showResetEmbedded && (
            <Tooltip>
              <TooltipTrigger
                render={
                  <Button type="button" variant="ghost" size="icon-sm" onClick={onResetEmbedded} aria-label="Back to embedded run report" />
                }
              >
                <RotateCcw className="size-4" />
              </TooltipTrigger>
              <TooltipContent>Back to embedded run report</TooltipContent>
            </Tooltip>
          )}

          <input
            ref={fileInputRef}
            type="file"
            accept=".html,.htm,.json,.jsonl"
            multiple
            className="sr-only"
            aria-label="Open report.html or run.json + results.jsonl"
            onChange={(e) => {
              if (e.target.files?.length) onOpenFiles(e.target.files)
              e.target.value = ""
            }}
          />
          <Tooltip>
            <TooltipTrigger
              render={
                <Button type="button" variant="outline" size="sm" onClick={() => fileInputRef.current?.click()} className="gap-1.5" aria-label="Open report file" />
              }
            >
              <FileUp className="size-3.5" />
              <span className="hidden sm:inline">Open</span>
            </TooltipTrigger>
            <TooltipContent>Open report.html or run artifacts</TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger
              render={
                <Button type="button" variant="ghost" size="icon-sm" onClick={onExportCsv} aria-label="Export filtered results as CSV" />
              }
            >
              <Download className="size-4" />
            </TooltipTrigger>
            <TooltipContent>Export filtered results (CSV)</TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger
              render={
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  onClick={onToggleTheme}
                  aria-label={themeMode === "dark" ? "Switch to light theme" : "Switch to dark theme"}
                />
              }
            >
              {themeMode === "dark" ? <Sun className="size-4" /> : <Moon className="size-4" />}
            </TooltipTrigger>
            <TooltipContent>{themeMode === "dark" ? "Light mode" : "Dark mode"}</TooltipContent>
          </Tooltip>
        </div>
      </div>
    </header>
  )
}
