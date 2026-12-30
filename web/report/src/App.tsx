import { useCallback, useEffect, useMemo, useState } from "react"
import { AppSidebar, MobileNavDrawer } from "@/components/app-sidebar"
import { DetailDrawer } from "@/components/detail-drawer"
import { FilterBar } from "@/components/filter-bar"
import { DashboardSkeleton } from "@/components/loading-error"
import { Onboarding } from "@/components/onboarding"
import { ReportHeader } from "@/components/report-header"
import { CasesView } from "@/components/views/cases-view"
import { DimensionsView } from "@/components/views/dimensions-view"
import { FailuresView } from "@/components/views/failures-view"
import { OverviewView } from "@/components/views/overview-view"
import { ResultsView } from "@/components/views/results-view"
import { TooltipProvider } from "@/components/ui/tooltip"
import { useDebouncedValue } from "@/hooks/use-debounced-value"
import { useReportData } from "@/hooks/use-report-data"
import { useReportFilters } from "@/hooks/use-report-filters"
import { useTheme } from "@/hooks/use-theme"
import { defaultDimension, deriveDrawerScope } from "@/lib/dimensions"
import { aggregate, buildCellSummaries, filterResults, isDefaultFilters, sortResults } from "@/lib/metrics"
import { resultsToCsv } from "@/lib/payload"
import { sameNavigation, type NavigationState } from "@/lib/url-state"

function downloadText(filename: string, text: string, mime = "text/csv;charset=utf-8") {
  const blob = new Blob([text], { type: mime })
  const url = URL.createObjectURL(blob)
  const a = document.createElement("a")
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  document.body.removeChild(a)
  URL.revokeObjectURL(url)
}

export default function App() {
  const { state, loadFiles, resetEmbedded, hasEmbedded } = useReportData()
  const { mode, toggle } = useTheme()
  const {
    filters,
    patchFilters,
    resetFilters,
    sort,
    setSort,
    selectedId,
    setSelectedId,
    nav,
    navigate,
    resetNavigation,
    page,
    setPage,
  } = useReportFilters()
  const [pageSize, setPageSize] = useState(25)
  const [fileError, setFileError] = useState<string | null>(null)
  const [mobileNavOpen, setMobileNavOpen] = useState(false)

  const payload = state.status === "ready" ? state.payload : null
  // Keep the input and URL sync immediate, but debounce full-haystack filtering by 150ms per keystroke.
  const debouncedKeyword = useDebouncedValue(filters.keyword, 150)
  const effectiveFilters = useMemo(
    () => (debouncedKeyword === filters.keyword ? filters : { ...filters, keyword: debouncedKeyword }),
    [filters, debouncedKeyword],
  )
  const isFiltered = !isDefaultFilters(effectiveFilters)

  const filteredResults = useMemo(
    () => (payload ? filterResults(payload.results, effectiveFilters) : []),
    [payload, effectiveFilters],
  )
  const sortedResults = useMemo(() => sortResults(filteredResults, sort), [filteredResults, sort])
  const pagedResults = useMemo(
    () => sortedResults.slice((page - 1) * pageSize, page * pageSize),
    [sortedResults, page, pageSize],
  )

  // Unfiltered view consumes payload.total directly; filtered slices recompute with Go-aligned aggregate().
  const totals = useMemo(() => {
    if (!payload) return null
    return isFiltered ? aggregate(filteredResults) : payload.total
  }, [payload, filteredResults, isFiltered])

  const contextMaxTrial = useMemo(
    () => filteredResults.reduce((max, r) => Math.max(max, r.trial || 0), 0) || 1,
    [filteredResults],
  )

  const orderedCellLabels = useMemo(() => payload?.cells.map((c) => c.label) ?? [], [payload])

  const cellSummaries = useMemo(() => {
    if (!payload) return []
    return isFiltered ? buildCellSummaries(filteredResults, orderedCellLabels) : payload.cells
  }, [payload, filteredResults, isFiltered, orderedCellLabels])

  const selectedResult = useMemo(
    () => (payload && selectedId ? payload.results.find((r) => r.id === selectedId) ?? null : null),
    [payload, selectedId],
  )

  // Deterministically derive drawer navigation scope from URL-restorable nav + filters,
  // so deep links, refresh, and Back/Forward always match the visible list context.
  const drawerScope = useMemo(
    () =>
      deriveDrawerScope({
        nav,
        filters: effectiveFilters,
        filteredResults,
        sortedResults,
        selectedId,
        orderedCellLabels,
      }),
    [nav, effectiveFilters, filteredResults, sortedResults, selectedId, orderedCellLabels],
  )

  const openResult = useCallback(
    (id: string) => {
      setSelectedId(id)
    },
    [setSelectedId],
  )

  const closeDrawer = useCallback(() => {
    setSelectedId(null)
  }, [setSelectedId])

  const handleOpenFiles = useCallback(
    async (files: FileList) => {
      setFileError(null)
      const ok = await loadFiles(files)
      if (!ok) {
        setFileError("Could not read that file. Drop a valid report.html, JSON payload, or run.json + results.jsonl.")
      } else {
        resetFilters()
        resetNavigation()
        setSelectedId(null)
      }
    },
    [loadFiles, resetFilters, resetNavigation, setSelectedId],
  )

  const handleExportCsv = useCallback(() => {
    if (!payload) return
    downloadText(`agore-${payload.run.id}-results.csv`, resultsToCsv(sortedResults))
  }, [payload, sortedResults])

  const handleNavigate = useCallback(
    (patch: Partial<NavigationState>) => {
      const resolved = {
        ...patch,
        ...(patch.view === "dimensions" && patch.dimension === undefined
          ? { dimension: defaultDimension(filteredResults) }
          : {}),
      }
      if (sameNavigation(nav, { ...nav, ...resolved })) return
      navigate(resolved)
      window.scrollTo({ top: 0, behavior: "smooth" })
    },
    [nav, navigate, filteredResults],
  )

  const handleCellClick = useCallback(
    (cellLabel: string) => {
      patchFilters({
        cells: filters.cells.length === 1 && filters.cells[0] === cellLabel ? [] : [cellLabel],
      })
    },
    [filters.cells, patchFilters],
  )

  const handleFocusCase = useCallback(
    (caseId: string | null, cellLabel: string | null) => {
      navigate({ view: "cases", caseId, cell: cellLabel })
    },
    [navigate],
  )

  // Global Escape resets filters when the detail drawer is closed.
  useEffect(() => {
    if (!payload || selectedResult) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !isDefaultFilters(filters)) {
        const target = e.target as HTMLElement | null
        if (target?.tagName === "INPUT" && target.id !== "filter-keyword") return
        resetFilters()
      }
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [payload, selectedResult, filters, resetFilters])

  if (state.status === "loading") {
    return (
      <TooltipProvider>
        <DashboardSkeleton />
      </TooltipProvider>
    )
  }

  if (state.status === "error") {
    return (
      <TooltipProvider>
        <Onboarding onOpenFiles={handleOpenFiles} error={state.error} />
      </TooltipProvider>
    )
  }

  if (state.status === "empty" || !payload || !totals) {
    return (
      <TooltipProvider>
        <Onboarding onOpenFiles={handleOpenFiles} error={fileError} />
      </TooltipProvider>
    )
  }

  return (
    <TooltipProvider>
      <div className="flex min-h-screen bg-background">
        <AppSidebar nav={nav} totals={totals} run={payload.run} onNavigate={handleNavigate} />
        <MobileNavDrawer
          open={mobileNavOpen}
          onOpenChange={setMobileNavOpen}
          nav={nav}
          totals={totals}
          run={payload.run}
          onNavigate={handleNavigate}
        />

        <div className="flex min-w-0 flex-1 flex-col">
          <ReportHeader
            payload={payload}
            nav={nav}
            isFiltered={isFiltered}
            onOpenMobileNav={() => setMobileNavOpen(true)}
            onNavigate={handleNavigate}
            onExportCsv={handleExportCsv}
            onOpenFiles={handleOpenFiles}
            onResetEmbedded={() => {
              resetEmbedded()
              resetFilters()
              resetNavigation()
              setSelectedId(null)
            }}
            showResetEmbedded={hasEmbedded() && state.source !== "embedded"}
            themeMode={mode}
            onToggleTheme={toggle}
          />

          <FilterBar
            payload={payload}
            filters={filters}
            onChange={patchFilters}
            onReset={resetFilters}
            resultCount={filteredResults.length}
          />

          <main className="w-full max-w-[1440px] flex-1 space-y-4 px-4 py-4 md:px-6 md:py-5">
            {nav.view === "overview" && (
              <OverviewView
                payload={payload}
                totals={totals}
                filteredResults={filteredResults}
                cellSummaries={cellSummaries}
                isFiltered={isFiltered}
                contextMaxTrial={contextMaxTrial}
                filters={filters}
                onStatusClick={(status) => patchFilters({ status })}
                onCellClick={handleCellClick}
                onScoreRange={(scoreRange) => patchFilters({ scoreRange })}
                onScorerClick={(scorer) => patchFilters({ scorer: filters.scorer === scorer ? null : scorer })}
              />
            )}

            {nav.view === "dimensions" && (
              <DimensionsView
                results={filteredResults}
                orderedCellLabels={orderedCellLabels}
                nav={nav}
                hasActiveFilters={isFiltered}
                onNavigate={handleNavigate}
                onApplyFilter={patchFilters}
                onOpenResult={openResult}
              />
            )}

            {nav.view === "cases" && (
              <CasesView
                results={filteredResults}
                orderedCells={orderedCellLabels}
                focusCaseId={nav.caseId}
                focusCell={nav.cell}
                onFocusCase={handleFocusCase}
                onApplyFilter={patchFilters}
                onOpenResult={openResult}
              />
            )}

            {nav.view === "failures" && (
              <FailuresView
                results={filteredResults}
                totals={totals}
                scorers={totals.scorers ?? {}}
                activeScorer={filters.scorer}
                onScorerClick={(scorer) => patchFilters({ scorer: filters.scorer === scorer ? null : scorer })}
                onFailureClick={(group) =>
                  patchFilters({ status: "all", keyword: "", scorer: null, ...group.filter })
                }
                onOpenResult={openResult}
              />
            )}

            {nav.view === "results" && (
              <ResultsView
                rows={pagedResults}
                totalFiltered={filteredResults.length}
                totalAll={payload.results.length}
                sort={sort}
                onSortChange={setSort}
                selectedId={selectedId}
                onSelect={(id) => openResult(id)}
                page={page}
                pageSize={pageSize}
                onPageChange={setPage}
                onPageSizeChange={(n) => {
                  setPageSize(n)
                  setPage(1)
                }}
                onClearFilters={resetFilters}
                onExportCsv={handleExportCsv}
              />
            )}

            <footer className="flex flex-wrap items-center justify-between gap-2 border-t border-border/60 pt-3 pb-1 text-[11px] text-muted-foreground">
              <span>
                <span className="font-medium text-foreground/80">agore-eval</span> · {filteredResults.length} of {payload.results.length} results across {payload.cells.length} cells
              </span>
              <span>
                <kbd className="rounded border border-border bg-muted px-1 font-mono text-[10px]">/</kbd> search ·{" "}
                <kbd className="rounded border border-border bg-muted px-1 font-mono text-[10px]">↑</kbd>
                <kbd className="rounded border border-border bg-muted px-1 font-mono text-[10px]">↓</kbd> rows ·{" "}
                <kbd className="rounded border border-border bg-muted px-1 font-mono text-[10px]">←</kbd>
                <kbd className="rounded border border-border bg-muted px-1 font-mono text-[10px]">→</kbd> drawer ·{" "}
                <kbd className="rounded border border-border bg-muted px-1 font-mono text-[10px]">Esc</kbd> clear filters
              </span>
            </footer>
          </main>
        </div>

        <DetailDrawer
          result={selectedResult}
          allResults={payload.results}
          filteredResults={drawerScope.results}
          scopeLabel={drawerScope.label}
          onSelect={setSelectedId}
          onClose={closeDrawer}
        />
      </div>
    </TooltipProvider>
  )
}
