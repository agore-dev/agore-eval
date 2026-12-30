import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { describe, expect, it, vi } from "vitest"
import { CasesView } from "@/components/views/cases-view"
import type { ReportResult } from "@/types/report"

function makeResults(count: number): ReportResult[] {
  return Array.from({ length: count }, (_, i) => ({
    id: `r-${i}`,
    case_id: `case-${String(i).padStart(3, "0")}`,
    trial: 1,
    status: "passed",
    cell: { agent: "a", model: "m", benchmark: "b" },
    cell_label: "agent=a model=m",
    usage: { latency_ms: 10, cost_usd: 0.001 },
  }))
}

function renderCases(results: ReportResult[]) {
  return render(
    <CasesView
      results={results}
      orderedCells={["agent=a model=m"]}
      focusCaseId={null}
      focusCell={null}
      onFocusCase={vi.fn()}
      onApplyFilter={vi.fn()}
      onOpenResult={vi.fn()}
    />,
  )
}

describe("CasesView pagination", () => {
  it("does not show a pagination bar for 100 cases or fewer", () => {
    renderCases(makeResults(100))
    expect(screen.getAllByRole("button", { name: /^Expand trials for case / })).toHaveLength(100)
    expect(screen.queryByRole("navigation", { name: "Case list pagination" })).not.toBeInTheDocument()
  })

  it("paginates large case lists in pages of 100", async () => {
    const user = userEvent.setup()
    renderCases(makeResults(230))

    expect(screen.getAllByRole("button", { name: /^Expand trials for case / })).toHaveLength(100)
    expect(screen.getByText("Showing 1–100 of 230 cases")).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Previous case page" })).toBeDisabled()

    await user.click(screen.getByRole("button", { name: "Next case page" }))
    expect(screen.getByText("Showing 101–200 of 230 cases")).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Expand trials for case case-100" })).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "Expand trials for case case-000" })).not.toBeInTheDocument()

    await user.click(screen.getByRole("button", { name: "Next case page" }))
    expect(screen.getAllByRole("button", { name: /^Expand trials for case / })).toHaveLength(30)
    expect(screen.getByText("Showing 201–230 of 230 cases")).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Next case page" })).toBeDisabled()
  })
})
