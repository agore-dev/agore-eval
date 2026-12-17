import { ArrowDown, ArrowUp, ArrowUpDown, ChevronLeft, ChevronRight, Download, SearchX } from "lucide-react"
import { useEffect, useRef } from "react"
import { StatusBadge } from "@/components/status-badge"
import { ScoreBar } from "@/components/score-bar"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { formatCost, formatLatency, formatTokens, resultScore, shortCellLabel } from "@/lib/format"
import { cn } from "@/lib/utils"
import type { ReportResult, SortField, SortState } from "@/types/report"

const COLUMNS: { field: SortField; label: string; align?: "right" | "left"; className?: string }[] = [
  { field: "status", label: "Status" },
  { field: "case_id", label: "Case" },
  { field: "cell_label", label: "Cell" },
  { field: "trial", label: "Trial", align: "right" },
  { field: "score", label: "Score" },
  { field: "latency_ms", label: "Latency", align: "right" },
  { field: "cost_usd", label: "Cost", align: "right" },
  { field: "tokens", label: "Tokens (in/out)", align: "right" },
]

export function ResultsTable({
  rows,
  totalFiltered,
  totalAll,
  sort,
  onSortChange,
  selectedId,
  onSelect,
  page,
  pageSize,
  onPageChange,
  onPageSizeChange,
  onClearFilters,
  onExportCsv,
}: {
  rows: ReportResult[]
  totalFiltered: number
  totalAll: number
  sort: SortState
  onSortChange: (s: SortState) => void
  selectedId: string | null
  onSelect: (id: string) => void
  page: number
  pageSize: number
  onPageChange: (p: number) => void
  onPageSizeChange: (n: number) => void
  onClearFilters: () => void
  onExportCsv: () => void
}) {
  const pageCount = Math.max(1, Math.ceil(totalFiltered / pageSize))
  const safePage = Math.min(page, pageCount)
  const start = totalFiltered === 0 ? 0 : (safePage - 1) * pageSize + 1
  const end = Math.min(totalFiltered, safePage * pageSize)
  const rowRefs = useRef(new Map<string, HTMLTableRowElement>())

  useEffect(() => {
    if (selectedId) {
      rowRefs.current.get(selectedId)?.scrollIntoView({ block: "nearest" })
    }
  }, [selectedId])

  const toggleSort = (field: SortField) => {
    if (sort.field === field) {
      onSortChange({ field, direction: sort.direction === "asc" ? "desc" : "asc" })
    } else {
      onSortChange({ field, direction: field === "case_id" || field === "cell_label" || field === "status" ? "asc" : "desc" })
    }
  }

  const onRowKeyDown = (e: React.KeyboardEvent<HTMLTableRowElement>, id: string, index: number) => {
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault()
      onSelect(id)
    } else if (e.key === "ArrowDown" && index + 1 < rows.length) {
      e.preventDefault()
      const next = rows[index + 1]
      rowRefs.current.get(next.id)?.focus()
    } else if (e.key === "ArrowUp" && index - 1 >= 0) {
      e.preventDefault()
      const prev = rows[index - 1]
      rowRefs.current.get(prev.id)?.focus()
    }
  }

  return (
    <Card id="results" className="scroll-mt-32 rounded-xl border-border/80 shadow-none">
      <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2 space-y-0 pb-3">
        <div className="flex items-baseline gap-2">
          <CardTitle className="text-sm font-semibold">Results</CardTitle>
          <span className="tabular text-xs text-muted-foreground" aria-live="polite">
            Showing {start}–{end} of {totalFiltered}
            {totalFiltered !== totalAll && ` (filtered from ${totalAll})`}
          </span>
        </div>
        <div className="flex items-center gap-2">
          <Select
            value={String(pageSize)}
            items={[25, 50, 100].map((n) => ({ value: String(n), label: `${n} / page` }))}
            onValueChange={(v) => onPageSizeChange(Number(v))}
          >
            <SelectTrigger size="sm" className="h-7 w-28 text-xs" aria-label="Rows per page">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {[25, 50, 100].map((n) => (
                <SelectItem key={n} value={String(n)} className="text-xs">
                  {n} / page
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Button type="button" variant="outline" size="sm" onClick={onExportCsv} className="h-7 gap-1.5 text-xs">
            <Download className="size-3.5" />
            Export CSV
          </Button>
        </div>
      </CardHeader>
      <CardContent className="space-y-3">
        {rows.length === 0 ? (
          <Empty className="min-h-56 border border-dashed border-border">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <SearchX />
              </EmptyMedia>
              <EmptyTitle>No matching results</EmptyTitle>
              <EmptyDescription>
                {totalAll === 0
                  ? "This run contains no results."
                  : "No results match the current filters. Try broadening your search or clearing filters."}
              </EmptyDescription>
            </EmptyHeader>
            {totalAll > 0 && (
              <EmptyContent>
                <Button type="button" variant="outline" size="sm" onClick={onClearFilters}>
                  Clear all filters
                </Button>
              </EmptyContent>
            )}
          </Empty>
        ) : (
          <div className="scrollbar-thin overflow-x-auto rounded-lg border border-border/70">
            <Table>
              <TableHeader className="bg-muted/40">
                <TableRow className="hover:bg-transparent">
                  {COLUMNS.map((col) => {
                    const active = sort.field === col.field
                    const ariaSort = active ? (sort.direction === "asc" ? "ascending" : "descending") : "none"
                    return (
                      <TableHead
                        key={col.field}
                        aria-sort={ariaSort}
                        className={cn("h-8 px-2.5 text-[11px]", col.align === "right" && "text-right")}
                      >
                        <button
                          type="button"
                          onClick={() => toggleSort(col.field)}
                          className={cn(
                            "inline-flex items-center gap-1 rounded-sm font-medium text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring",
                            active && "text-foreground",
                            col.align === "right" && "flex-row-reverse",
                          )}
                        >
                          {col.label}
                          {active ? (
                            sort.direction === "asc" ? (
                              <ArrowUp className="size-3" />
                            ) : (
                              <ArrowDown className="size-3" />
                            )
                          ) : (
                            <ArrowUpDown className="size-3 opacity-40" />
                          )}
                        </button>
                      </TableHead>
                    )
                  })}
                  <TableHead className="h-8 px-2.5 text-[11px]">Tags</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((r, index) => {
                  const score = resultScore(r)
                  const selected = r.id === selectedId
                  const tags = r.tags ?? []
                  return (
                    <TableRow
                      key={r.id}
                      ref={(el) => {
                        if (el) rowRefs.current.set(r.id, el)
                        else rowRefs.current.delete(r.id)
                      }}
                      data-state={selected ? "selected" : undefined}
                      tabIndex={0}
                      aria-selected={selected}
                      onClick={() => onSelect(r.id)}
                      onKeyDown={(e) => onRowKeyDown(e, r.id, index)}
                      className={cn(
                        "cursor-pointer outline-none transition-colors focus-visible:bg-accent/70 focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
                        selected && "bg-accent/80 hover:bg-accent",
                      )}
                    >
                      <TableCell className="px-2.5 py-2">
                        <StatusBadge status={r.status} />
                      </TableCell>
                      <TableCell className="max-w-56 truncate px-2.5 py-2 font-mono text-xs font-medium text-foreground" title={r.case_id}>
                        {r.case_id}
                      </TableCell>
                      <TableCell className="max-w-52 truncate px-2.5 py-2 font-mono text-[11px] text-muted-foreground" title={r.cell_label}>
                        {shortCellLabel(r.cell_label)}
                      </TableCell>
                      <TableCell className="tabular px-2.5 py-2 text-right text-xs text-muted-foreground">
                        {r.trial}
                      </TableCell>
                      <TableCell className="px-2.5 py-2">
                        <ScoreBar value={score} />
                      </TableCell>
                      <TableCell className="tabular px-2.5 py-2 text-right text-xs text-muted-foreground">
                        {formatLatency(r.usage?.latency_ms)}
                      </TableCell>
                      <TableCell className="tabular px-2.5 py-2 text-right text-xs text-muted-foreground">
                        {formatCost(r.usage?.cost_usd ?? 0)}
                      </TableCell>
                      <TableCell className="tabular px-2.5 py-2 text-right text-[11px] text-muted-foreground whitespace-nowrap">
                        {formatTokens(r.usage?.input_tokens ?? 0)} / {formatTokens(r.usage?.output_tokens ?? 0)}
                      </TableCell>
                      <TableCell className="max-w-40 px-2.5 py-2">
                        <div className="flex flex-wrap gap-1">
                          {tags.slice(0, 2).map((t) => (
                            <Badge key={t} variant="secondary" className="h-4.5 px-1.5 text-[10px] font-normal">
                              {t}
                            </Badge>
                          ))}
                          {tags.length > 2 && (
                            <Badge variant="outline" className="h-4.5 px-1 text-[10px] font-normal" title={tags.slice(2).join(", ")}>
                              +{tags.length - 2}
                            </Badge>
                          )}
                        </div>
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          </div>
        )}

        {totalFiltered > 0 && (
          <div className="flex items-center justify-between gap-2 pt-1">
            <span className="tabular text-xs text-muted-foreground">
              Page {safePage} of {pageCount}
            </span>
            <div className="flex items-center gap-1.5">
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={safePage <= 1}
                onClick={() => onPageChange(safePage - 1)}
                className="h-7 gap-1 text-xs"
              >
                <ChevronLeft className="size-3.5" />
                Previous
              </Button>
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={safePage >= pageCount}
                onClick={() => onPageChange(safePage + 1)}
                className="h-7 gap-1 text-xs"
              >
                Next
                <ChevronRight className="size-3.5" />
              </Button>
            </div>
          </div>
        )}
      </CardContent>
    </Card>
  )
}
