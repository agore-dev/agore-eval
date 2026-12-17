import { ResultsTable } from "@/components/results-table"
import { ViewHeader } from "@/components/views/view-header"
import type { ReportResult, SortState } from "@/types/report"

export function ResultsView({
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
  return (
    <div className="space-y-4">
      <ViewHeader
        title="Results Explorer"
        description="Every trial in the current filtered slice. Sort any column, navigate rows with ↑/↓, and press Enter to open evidence."
      />
      <ResultsTable
        rows={rows}
        totalFiltered={totalFiltered}
        totalAll={totalAll}
        sort={sort}
        onSortChange={onSortChange}
        selectedId={selectedId}
        onSelect={onSelect}
        page={page}
        pageSize={pageSize}
        onPageChange={onPageChange}
        onPageSizeChange={onPageSizeChange}
        onClearFilters={onClearFilters}
        onExportCsv={onExportCsv}
      />
    </div>
  )
}
