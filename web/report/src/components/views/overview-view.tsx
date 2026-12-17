import { CellComparison } from "@/components/charts/cell-comparison"
import { ScoreDistribution } from "@/components/charts/score-distribution"
import { ScorerBreakdownCard } from "@/components/charts/scorer-and-failures"
import { KpiCards } from "@/components/kpi-cards"
import { RunInfoCard } from "@/components/run-info-card"
import type { FilterState, ReportPayload, ReportResult, StatusFilter, Totals } from "@/types/report"
import type { CellSummary } from "@/types/report"

export function OverviewView({
  payload,
  totals,
  filteredResults,
  cellSummaries,
  isFiltered,
  contextMaxTrial,
  filters,
  onStatusClick,
  onCellClick,
  onScoreRange,
  onScorerClick,
}: {
  payload: ReportPayload
  totals: Totals
  filteredResults: ReportResult[]
  cellSummaries: CellSummary[]
  isFiltered: boolean
  contextMaxTrial: number
  filters: FilterState
  onStatusClick: (status: StatusFilter) => void
  onCellClick: (cellLabel: string) => void
  onScoreRange: (range: [number, number] | null) => void
  onScorerClick: (scorer: string) => void
}) {
  return (
    <div className="space-y-4">
      <RunInfoCard payload={payload} />
      <KpiCards
        totals={totals}
        baseline={payload.total}
        results={filteredResults}
        filtered={isFiltered}
        maxTrial={contextMaxTrial}
        onStatusClick={onStatusClick}
      />
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        <div className="xl:col-span-7">
          <CellComparison
            cells={cellSummaries}
            total={totals}
            totalScorers={totals.scorers}
            metrics={payload.metrics}
            selectedCell={filters.cells.length === 1 ? filters.cells[0] : null}
            onCellClick={onCellClick}
          />
        </div>
        <div className="space-y-4 xl:col-span-5">
          <ScoreDistribution
            results={filteredResults}
            activeRange={filters.scoreRange}
            onSelectRange={onScoreRange}
          />
          <ScorerBreakdownCard
            scorers={totals.scorers ?? {}}
            activeScorer={filters.scorer}
            onScorerClick={onScorerClick}
          />
        </div>
      </div>
    </div>
  )
}
