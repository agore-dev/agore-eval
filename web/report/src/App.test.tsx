import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import App from "@/App"
import { emptyFilters, filterResults } from "@/lib/metrics"
import { PAYLOAD_PLACEHOLDER } from "@/lib/payload"
import type { ReportPayload } from "@/types/report"
import sampleJson from "../public/sample-report.json"

const sample = sampleJson as unknown as ReportPayload

function embedPayload(payload: ReportPayload | null) {
  document.getElementById("report-data")?.remove()
  const el = document.createElement("script")
  el.id = "report-data"
  el.type = "application/json"
  el.textContent = payload ? JSON.stringify(payload).replace(/<\//g, "<\\/") : PAYLOAD_PLACEHOLDER
  document.head.appendChild(el)
}

async function goToView(user: ReturnType<typeof userEvent.setup>, label: string) {
  const nav = screen.getByRole("navigation", { name: "Report views" })
  await user.click(within(nav).getByRole("button", { name: new RegExp(`^${label}`) }))
}

beforeEach(() => {
  window.location.hash = ""
  embedPayload(sample)
})

afterEach(() => {
  cleanup()
  document.getElementById("report-data")?.remove()
  window.location.hash = ""
})

describe("Agore Eval Report SPA — multi-view IA", () => {
  it("renders compact top bar, sidebar, and Overview with expandable Run info card", async () => {
    const user = userEvent.setup()
    render(<App />)

    expect(await screen.findByRole("heading", { name: "coding-assistant-eval" })).toBeInTheDocument()
    expect(screen.getByRole("navigation", { name: "Breadcrumb" })).toHaveTextContent("Overview")
    expect(screen.getByRole("navigation", { name: "Report views" })).toBeInTheDocument()

    // Metadata is tucked away until Run details is expanded.
    expect(screen.queryByText("Definition")).not.toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: "Show run metadata" }))
    expect(screen.getByText("Definition")).toBeInTheDocument()
    expect(screen.getByText("Config hash")).toBeInTheDocument()
    expect(screen.getByText(sample.run.config_hash)).toBeInTheDocument()

    const kpis = screen.getByLabelText("Key metrics")
    expect(within(kpis).getByText("12.8%")).toBeInTheDocument()
    expect(within(kpis).getByText("26.7")).toBeInTheDocument()
    expect(within(kpis).getByText("90")).toBeInTheDocument()
    expect(screen.getByText("Cell Comparison")).toBeInTheDocument()
    expect(screen.getByText("Score Distribution")).toBeInTheDocument()
    expect(screen.getByLabelText("Filter by evaluation cell")).toHaveTextContent("All cells (6)")
  })

  it("navigates views via sidebar with URL hash and browser back/forward", async () => {
    const user = userEvent.setup()
    render(<App />)
    await screen.findByRole("heading", { name: "coding-assistant-eval" })

    await goToView(user, "Dimensions")
    expect(await screen.findByRole("heading", { name: "Dimension Explorer" })).toBeInTheDocument()
    await waitFor(() => expect(window.location.hash).toContain("view=dimensions"))

    await goToView(user, "Results")
    expect(await screen.findByRole("heading", { name: "Results Explorer" })).toBeInTheDocument()
    expect(screen.getByText("Showing 1–25 of 90")).toBeInTheDocument()
    await waitFor(() => expect(window.location.hash).toContain("view=results"))

    act(() => {
      window.history.back()
    })
    await waitFor(() => expect(window.location.hash).toContain("view=dimensions"))
    expect(await screen.findByRole("heading", { name: "Dimension Explorer" })).toBeInTheDocument()
  })

  it("drills Run → model group → case → trial evidence with breadcrumbs and back path", async () => {
    const user = userEvent.setup()
    render(<App />)
    await screen.findByRole("heading", { name: "coding-assistant-eval" })

    await goToView(user, "Dimensions")
    // Model is the default populated axis; ranking shows nova-fast and nova-pro.
    expect(await screen.findByText("Model ranking")).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: /Drill into Model nova-pro/ }))

    expect(await screen.findByText("Cells in nova-pro")).toBeInTheDocument()
    expect(screen.getByText("Cases in nova-pro")).toBeInTheDocument()
    expect(screen.getByRole("navigation", { name: "Breadcrumb" })).toHaveTextContent("Model")
    expect(screen.getByRole("navigation", { name: "Breadcrumb" })).toHaveTextContent("nova-pro")
    await waitFor(() => expect(window.location.hash).toContain("group=nova-pro"))

    await user.click(screen.getByRole("button", { name: /Inspect trials of case fix-addition: 2\/9 passed/ }))
    expect(await screen.findByText("Trial evidence")).toBeInTheDocument()
    await waitFor(() => expect(window.location.hash).toContain("dimcase=fix-addition"))

    await user.click(screen.getByRole("button", { name: /Open evidence for fix-addition patcher · nova-pro trial 2/ }))
    const drawer = await screen.findByRole("dialog", { name: "fix-addition" })
    expect(within(drawer).getByRole("button", { name: "Trial 2: passed" })).toHaveAttribute("aria-pressed", "true")
    // Drawer navigation stays scoped to the 9 trials of nova-pro / fix-addition in displayed row order.
    expect(within(drawer).getByTestId("drawer-scope-counter")).toHaveTextContent(
      "Result 5 of 9 in nova-pro / fix-addition",
    )
    await user.click(within(drawer).getByRole("button", { name: "Previous result (Left arrow)" }))
    expect(within(drawer).getByRole("button", { name: "Trial 1: passed" })).toHaveAttribute("aria-pressed", "true")
    expect(within(drawer).getByTestId("drawer-scope-counter")).toHaveTextContent("Result 4 of 9 in nova-pro / fix-addition")
    await user.click(within(drawer).getByRole("button", { name: "Next result (Right arrow)" }))
    await user.click(within(drawer).getByRole("button", { name: "Next result (Right arrow)" }))
    expect(within(drawer).getByRole("button", { name: "Trial 3: failed" })).toHaveAttribute("aria-pressed", "true")
    expect(within(drawer).getByTestId("drawer-scope-counter")).toHaveTextContent("Result 6 of 9 in nova-pro / fix-addition")
    await user.click(within(drawer).getByRole("button", { name: "Previous result (Left arrow)" }))
    expect(within(drawer).getByRole("button", { name: "Trial 2: passed" })).toHaveAttribute("aria-pressed", "true")
    expect(within(drawer).getByTestId("drawer-scope-counter")).toHaveTextContent("Result 5 of 9 in nova-pro / fix-addition")

    await user.click(within(drawer).getByRole("tab", { name: "Workspace Diff" }))
    expect(within(drawer).getByText("math_utils.py")).toBeInTheDocument()
    expect(within(drawer).getByText("return a + b")).toBeInTheDocument()

    await user.keyboard("{Escape}")
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument())

    // Breadcrumb back to group, then back to Model ranking.
    await user.click(within(screen.getByRole("navigation", { name: "Breadcrumb" })).getByRole("button", { name: "nova-pro" }))
    expect(await screen.findByText("Cells in nova-pro")).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: "All models" }))
    expect(await screen.findByText("Model ranking")).toBeInTheDocument()
  })

  it("handles empty dimensions, single-value dimensions, and filtered-out groups", async () => {
    const user = userEvent.setup()
    render(<App />)
    await screen.findByRole("heading", { name: "coding-assistant-eval" })
    await goToView(user, "Dimensions")
    await screen.findByText("Model ranking")

    // Empty dimension state (no skills installed in this run).
    await user.click(screen.getByRole("tab", { name: /^Skill/ }))
    expect(await screen.findByText("No skill data")).toBeInTheDocument()
    expect(screen.getByText(/No skills were installed in this run/)).toBeInTheDocument()

    // Single-value dimension state (one benchmark).
    await user.click(screen.getByRole("tab", { name: /^Benchmark/ }))
    expect(await screen.findByText("Benchmark ranking")).toBeInTheDocument()
    expect(screen.getByText(/Only one benchmark value is present/)).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: /Drill into Benchmark repo-tasks/ }))
    expect(await screen.findByText("Cells in repo-tasks")).toBeInTheDocument()

    // Applying a conflicting global filter empties the selected group with a recovery path.
    act(() => {
      window.location.hash = "#view=dimensions&dim=model&group=missing-model"
      window.dispatchEvent(new PopStateEvent("popstate"))
    })
    expect(await screen.findByText("Group “missing-model” is not in this slice")).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: /Back to all models/ }))
    expect(await screen.findByText("Model ranking")).toBeInTheDocument()
  })

  it("cross-filters KPIs, Cell Comparison, hash, and Results rows; brand resets filters", async () => {
    const user = userEvent.setup()
    render(<App />)
    await screen.findByText("Cell Comparison")

    await user.click(within(document.getElementById("filter-status")!).getByRole("button", { name: /Errors/ }))
    expect(within(screen.getByLabelText("Key metrics")).getAllByText("0.0%").length).toBeGreaterThan(0)

    const cellMatrix = screen.getByRole("table", { name: /Cell metric Matrix/ })
    const totalRow = within(cellMatrix).getByText("Total").closest("tr")!
    expect(within(totalRow).getByText("30")).toBeInTheDocument()

    await goToView(user, "Results")
    expect(await screen.findByText("Showing 1–25 of 30 (filtered from 90)")).toBeInTheDocument()
    document.querySelectorAll("#results tbody tr").forEach((tr) =>
      expect(tr.querySelector("[data-status]")).toHaveAttribute("data-status", "error"),
    )
    await waitFor(() => expect(window.location.hash).toContain("status=error"))

    await user.click(screen.getByRole("button", { name: "Open navigation menu" }))
    const mobileNav = await screen.findByRole("dialog", { name: "Report navigation" })
    await user.click(within(mobileNav).getByRole("button", { name: /^Overview/ }))
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "Report navigation" })).not.toBeInTheDocument())
  })

  it("keeps pass@k / pass^k in the filtered trial context and supports keyboard cell filtering", async () => {
    const user = userEvent.setup()
    render(<App />)
    await screen.findByText("Cell Comparison")

    act(() => {
      window.location.hash = "#trial=1"
      window.dispatchEvent(new PopStateEvent("popstate"))
    })
    expect(await screen.findByText("pass@1 / pass^1")).toBeInTheDocument()
    const kpis = screen.getByLabelText("Key metrics")
    expect(within(kpis).getAllByText("15.4%")).toHaveLength(2)
    expect(within(kpis).getByText(/pass\^1 15\.4%/)).toBeInTheDocument()

    act(() => {
      window.location.hash = ""
      window.dispatchEvent(new PopStateEvent("popstate"))
    })
    await screen.findByText("pass@3 / pass^3")

    const cellMatrix = screen.getByRole("table", { name: /Cell metric Matrix/ })
    const row = within(cellMatrix).getByRole("button", { name: "Filter by cell agent=loopy model=nova-pro" })
    row.focus()
    await user.keyboard("{Enter}")
    await goToView(user, "Results")
    expect(await screen.findByText("Showing 1–15 of 15 (filtered from 90)")).toBeInTheDocument()
  })

  it("searches with empty-state recovery and drills from Cases matrix into trial evidence", async () => {
    const user = userEvent.setup()
    render(<App />)
    const input = await screen.findByLabelText("Search results by keyword")

    await user.type(input, "zzz-no-such-case")
    await goToView(user, "Results")
    expect(await screen.findByText("No matching results")).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: "Clear all filters" }))
    expect(await screen.findByText("Showing 1–25 of 90")).toBeInTheDocument()

    await goToView(user, "Cases")
    expect(await screen.findByText("Case × Cell Matrix")).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: /fix-addition on agent=patcher model=nova-fast: 2\/3 passed/ }))

    // P2-3: matrix context stays intact (all 5 cases and 6 cells remain) and the 3-trial panel opens.
    expect(screen.getByRole("button", { name: /configure-port on agent=loopy model=nova-fast/ })).toBeInTheDocument()
    expect(screen.getByRole("button", { name: /strict-output on agent=solver model=nova-pro/ })).toBeInTheDocument()
    expect(await screen.findByText("Trials:")).toBeInTheDocument()
    await waitFor(() => expect(window.location.hash).toContain("focus=fix-addition"))
    expect(new URLSearchParams(window.location.hash.slice(1)).get("focuscell")).toBe("agent=patcher model=nova-fast")

    await user.click(screen.getByRole("button", { name: /Open trial 2 evidence for fix-addition/ }))
    const caseDrawer = await screen.findByRole("dialog", { name: "fix-addition" })
    expect(within(caseDrawer).getByTestId("drawer-scope-counter")).toHaveTextContent(
      "Result 2 of 3 in patcher · nova-fast / case fix-addition",
    )
    await user.keyboard("{Escape}")
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument())

    // Keyboard activation on another tile (Space) drills into its 3 trials as well.
    const kbTile = screen.getByRole("button", { name: /configure-port on agent=solver model=nova-pro/ })
    kbTile.focus()
    await user.keyboard(" ")
    expect(await screen.findByRole("button", { name: /Open trial 1 evidence for configure-port on agent=solver model=nova-pro/ })).toBeInTheDocument()
  })

  it("P1-1: filters a Benchmark group structurally without collapsing to zero results", async () => {
    const user = userEvent.setup()
    render(<App />)
    await screen.findByRole("heading", { name: "coding-assistant-eval" })
    await goToView(user, "Dimensions")
    await screen.findByText("Model ranking")

    await user.click(screen.getByRole("tab", { name: /^Benchmark/ }))
    await user.click(await screen.findByRole("button", { name: /Drill into Benchmark repo-tasks/ }))
    await user.click(screen.getByRole("button", { name: "Filter report to this group" }))

    // Exactly one Benchmark chip is rendered (no duplicate from dimension + explicit branches).
    expect(screen.getAllByText("Benchmark: repo-tasks")).toHaveLength(1)
    await waitFor(() => expect(window.location.hash).toContain("benchmarks=repo-tasks"))
    await goToView(user, "Results")
    expect(await screen.findByText("Showing 1–25 of 90")).toBeInTheDocument()

    // Removing the single chip clears the structured benchmark filter.
    await user.click(screen.getByRole("button", { name: "Remove filter Benchmark: repo-tasks" }))
    expect(screen.queryByText("Benchmark: repo-tasks")).not.toBeInTheDocument()
    await waitFor(() => expect(window.location.hash).not.toContain("benchmarks="))
  })

  it("P3-2: preserves the active dimension when clicking the dimension breadcrumb from a group", async () => {
    const user = userEvent.setup()
    render(<App />)
    await screen.findByRole("heading", { name: "coding-assistant-eval" })
    await goToView(user, "Dimensions")
    await screen.findByText("Model ranking")

    await user.click(screen.getByRole("tab", { name: /^Tag/ }))
    await user.click(await screen.findByRole("button", { name: /Drill into Tag smoke/ }))
    expect(await screen.findByText("Cells in smoke")).toBeInTheDocument()

    await user.click(within(screen.getByRole("navigation", { name: "Breadcrumb" })).getByRole("button", { name: "Tag" }))
    expect(await screen.findByText("Tag ranking")).toBeInTheDocument()
    expect(screen.queryByText("Model ranking")).not.toBeInTheDocument()
    await waitFor(() => expect(window.location.hash).toContain("dim=tag"))
  })

  it("P3-3: debounces keyword history.replaceState while keeping drawer open synchronous", async () => {
    const initialUser = userEvent.setup()
    const replaceSpy = vi.spyOn(window.history, "replaceState")
    render(<App />)
    await screen.findByText("Cell Comparison")
    await goToView(initialUser, "Results")
    await screen.findByText("Showing 1–25 of 90")
    replaceSpy.mockClear()

    vi.useFakeTimers()
    try {
      const input = screen.getByLabelText("Search results by keyword")
      fireEvent.change(input, { target: { value: "c" } })
      fireEvent.change(input, { target: { value: "configure" } })
      expect(replaceSpy).not.toHaveBeenCalled()

      act(() => {
        vi.advanceTimersByTime(149)
      })
      expect(replaceSpy).not.toHaveBeenCalled()
      act(() => {
        vi.advanceTimersByTime(1)
      })
      expect(replaceSpy).toHaveBeenCalledTimes(1)
      expect(String(replaceSpy.mock.calls[0][2])).toContain("q=configure")

      fireEvent.change(input, { target: { value: "" } })
      act(() => {
        vi.advanceTimersByTime(150)
      })
      replaceSpy.mockClear()

      fireEvent.click(document.querySelector("#results tbody tr") as HTMLElement)
      // Drawer open syncs result= immediately without waiting for the debounce timer.
      expect(replaceSpy).toHaveBeenCalledTimes(1)
      expect(String(replaceSpy.mock.calls[0][2])).toContain("result=")
    } finally {
      vi.useRealTimers()
      replaceSpy.mockRestore()
    }
  })

  it("debounces keyword result filtering by 150ms while keeping input value immediate", async () => {
    render(<App />)
    await screen.findByText("Cell Comparison")
    const input = screen.getByLabelText("Search results by keyword") as HTMLInputElement
    const bar = input.closest(".sticky") as HTMLElement

    vi.useFakeTimers()
    try {
      fireEvent.change(input, { target: { value: "fix-addition" } })
      expect(input.value).toBe("fix-addition")
      expect(bar.textContent).toContain("90 / 90")

      act(() => {
        vi.advanceTimersByTime(149)
      })
      expect(bar.textContent).toContain("90 / 90")

      act(() => {
        vi.advanceTimersByTime(1)
      })
      const expected = filterResults(sample.results, { ...emptyFilters(), keyword: "fix-addition" }).length
      expect(expected).toBeLessThan(90)
      expect(bar.textContent).toContain(`${expected} / 90`)
    } finally {
      vi.useRealTimers()
    }
  })

  it("shows cache stats metadata when total.cache is present and omits it otherwise", async () => {
    const user = userEvent.setup()
    const withCache: ReportPayload = {
      ...sample,
      total: {
        ...sample.total,
        cache: { rollouts_hit: 12, rollouts_total: 20, scores_hit: 5, saved_cost_usd: 1.23456, saved_latency_ms: 45000 },
      },
    }
    embedPayload(withCache)
    const first = render(<App />)
    await user.click(await screen.findByRole("button", { name: "Show run metadata" }))
    expect(await screen.findByText("12/20 rollouts hit · saved $1.2346")).toBeInTheDocument()
    first.unmount()

    embedPayload(sample)
    render(<App />)
    await user.click(await screen.findByRole("button", { name: "Show run metadata" }))
    expect(screen.queryByText(/rollouts hit · saved/)).not.toBeInTheDocument()
  })

  it("P1-2: restores drawer scope on deep link and remount, and stays consistent across Back/Forward", async () => {
    const user = userEvent.setup()
    const target = sample.results.find(
      (r) => r.case_id === "fix-addition" && r.cell.model === "nova-pro" && r.cell.agent === "patcher" && r.trial === 2,
    )!
    window.location.hash = `#view=dimensions&dim=model&group=nova-pro&dimcase=fix-addition&result=${encodeURIComponent(target.id)}`

    const first = render(<App />)
    const drawer = await screen.findByRole("dialog", { name: "fix-addition" })
    expect(within(drawer).getByTestId("drawer-scope-counter")).toHaveTextContent(
      "Result 5 of 9 in nova-pro / fix-addition",
    )
    first.unmount()

    // Remount (refresh) from the exact same URL restores the identical 9-trial scope.
    render(<App />)
    const remounted = await screen.findByRole("dialog", { name: "fix-addition" })
    expect(within(remounted).getByTestId("drawer-scope-counter")).toHaveTextContent(
      "Result 5 of 9 in nova-pro / fix-addition",
    )
    cleanup()

    // Results drawer → Dimensions → group → case → trial → Back / Forward.
    window.location.hash = "#view=results"
    render(<App />)
    await screen.findByText("Showing 1–25 of 90")
    await user.click(document.querySelector("#results tbody tr") as HTMLElement)
    await screen.findByRole("dialog")
    await user.keyboard("{Escape}")
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument())

    await goToView(user, "Dimensions")
    await user.click(await screen.findByRole("button", { name: /Drill into Model nova-pro/ }))
    await user.click(await screen.findByRole("button", { name: /Inspect trials of case fix-addition/ }))
    await user.click(await screen.findByRole("button", { name: /Open evidence for fix-addition patcher · nova-pro trial 2/ }))
    expect(within(await screen.findByRole("dialog", { name: "fix-addition" })).getByTestId("drawer-scope-counter")).toHaveTextContent(
      "Result 5 of 9 in nova-pro / fix-addition",
    )

    await user.keyboard("{Escape}")
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument())
    await waitFor(() => expect(window.location.hash).not.toContain("result="))

    act(() => {
      window.history.back()
    })
    expect(await screen.findByText("Cells in nova-pro")).toBeInTheDocument()
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument()

    act(() => {
      window.history.back()
    })
    expect(await screen.findByText("Model ranking")).toBeInTheDocument()

    act(() => {
      window.history.forward()
    })
    expect(await screen.findByText("Cells in nova-pro")).toBeInTheDocument()

    act(() => {
      window.history.forward()
    })
    expect(await screen.findByText("Trial evidence")).toBeInTheDocument()
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument()

    // Reopen trial on E3 (replaceState), go Back to E2, then Forward restores E3 with result= and reopens drawer.
    await user.click(await screen.findByRole("button", { name: /Open evidence for fix-addition patcher · nova-pro trial 2/ }))
    await screen.findByRole("dialog", { name: "fix-addition" })
    act(() => {
      window.history.back()
    })
    expect(await screen.findByText("Cells in nova-pro")).toBeInTheDocument()
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument()

    act(() => {
      window.history.forward()
    })
    const restored = await screen.findByRole("dialog", { name: "fix-addition" })
    expect(within(restored).getByTestId("drawer-scope-counter")).toHaveTextContent(
      "Result 5 of 9 in nova-pro / fix-addition",
    )
  })

  it("P2-1: keeps empty-dimension deep links, tab selection, and body consistent across switches and remounts", async () => {
    const user = userEvent.setup()
    window.location.hash = "#view=dimensions&dim=skill"
    const view = render(<App />)

    expect(await screen.findByText("No skill data")).toBeInTheDocument()
    expect(screen.queryByText("Agent ranking")).not.toBeInTheDocument()
    expect(screen.getByRole("tab", { name: /^Skill/ })).toHaveAttribute("aria-selected", "true")
    expect(screen.getByRole("navigation", { name: "Breadcrumb" })).toHaveTextContent("Skill")

    await user.click(screen.getByRole("tab", { name: /^Agent/ }))
    expect(await screen.findByText("Agent ranking")).toBeInTheDocument()
    await user.click(screen.getByRole("tab", { name: /^Skill/ }))
    expect(await screen.findByText("No skill data")).toBeInTheDocument()
    view.unmount()

    render(<App />)
    expect(await screen.findByText("No skill data")).toBeInTheDocument()
    expect(screen.queryByText("Agent ranking")).not.toBeInTheDocument()
  })

  it("P2-2: does not push duplicate history entries on repeated active view or tab clicks", async () => {
    const user = userEvent.setup()
    const pushSpy = vi.spyOn(window.history, "pushState")
    render(<App />)
    await screen.findByRole("heading", { name: "coding-assistant-eval" })

    await goToView(user, "Overview")
    await goToView(user, "Overview")
    expect(pushSpy).toHaveBeenCalledTimes(0)

    await goToView(user, "Dimensions")
    expect(pushSpy).toHaveBeenCalledTimes(1)
    await user.click(screen.getByRole("tab", { name: /^Model/ }))
    await user.click(screen.getByRole("tab", { name: /^Model/ }))
    expect(pushSpy).toHaveBeenCalledTimes(1)

    await user.click(screen.getByRole("tab", { name: /^Agent/ }))
    expect(pushSpy).toHaveBeenCalledTimes(2)
    await user.click(screen.getByRole("tab", { name: /^Agent/ }))
    expect(pushSpy).toHaveBeenCalledTimes(2)

    await goToView(user, "Cases")
    expect(pushSpy).toHaveBeenCalledTimes(3)
    await user.click(screen.getByRole("button", { name: /fix-addition on agent=patcher model=nova-fast/ }))
    expect(pushSpy).toHaveBeenCalledTimes(4)
    await goToView(user, "Cases")
    expect(pushSpy).toHaveBeenCalledTimes(4)
    pushSpy.mockRestore()
  })

  it("triages Failures view and filters empty-rationale groups without zero-match fallbacks", async () => {
    const user = userEvent.setup()
    const noRationale = sample.results.find((r) => r.status === "failed")!
    embedPayload({
      ...sample,
      results: [
        {
          ...noRationale,
          id: "empty-rationale-1",
          scores: [{ grader_id: "strict_exact", kind: "programmatic", value: 0, label: "fail", rationale: "", status: "scored" }],
        },
      ],
    })
    render(<App />)
    await screen.findByRole("heading", { name: "coding-assistant-eval" })
    await goToView(user, "Failures")

    expect(await screen.findByText("Failures & Errors")).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: /Failed strict_exact \(no rationale recorded\)/ }))
    expect(screen.getByLabelText("Active filters")).toHaveTextContent("Status: failed")
    expect(screen.getByLabelText("Active filters")).toHaveTextContent("Scorer: strict_exact")
    expect(screen.getByText("Non-passing trials")).toBeInTheDocument()
  })

  it("renders MCP tool calls, judge evidence, and inclusive cost without double counting", async () => {
    const user = userEvent.setup()
    const mcpPayload: ReportPayload = {
      ...sample,
      run: { ...sample.run, evaluation: "mcp-judge-eval", trials: 1 },
      total: {
        ...sample.total,
        results: 1,
        passed: 1,
        failed: 0,
        errors: 0,
        skipped: 0,
        pass_rate: 1,
        cost_usd: 0.05,
      },
      cells: [],
      results: [
        {
          id: "mcp-1",
          case_id: "remember-value",
          trial: 1,
          status: "passed",
          cell: { agent: "solver", model: "mock", mcp: "memory", benchmark: "memory" },
          cell_label: "agent=solver model=mock mcp=memory",
          input: "Store kept",
          final: "value=kept",
          usage: { cost_usd: 0.05, judge_cost_usd: 0.02, latency_ms: 25, input_tokens: 12, output_tokens: 8 },
          scores: [
            {
              grader_id: "llm_judge",
              kind: "llm",
              dimension: "quality",
              value: 0.9,
              label: "pass",
              rationale: "Value stored and recalled accurately.",
              evidence: ["set_value called with kept", "get_value returned kept"],
              confidence: 0.95,
              cost_usd: 0.02,
              status: "scored",
            },
          ],
          tools: [{ name: "mcp:memory/set_value", turn: 1, status: "ok", args: { value: "kept" }, result: { ok: true } }],
        },
      ],
    }
    embedPayload(mcpPayload)
    render(<App />)

    expect((await screen.findAllByText("$0.0500")).length).toBeGreaterThan(0)
    expect(screen.getByText(/incl\. \$0\.0200 judge/)).toBeInTheDocument()

    await goToView(user, "Results")
    await user.click(document.querySelector("#results tbody tr") as HTMLElement)
    const drawer = await screen.findByRole("dialog", { name: "remember-value" })

    await user.click(within(drawer).getByRole("tab", { name: /Scores/ }))
    expect(within(drawer).getByText("Value stored and recalled accurately.")).toBeInTheDocument()
    expect(within(drawer).getByText("set_value called with kept")).toBeInTheDocument()
    expect(within(drawer).getByText("confidence: 95%")).toBeInTheDocument()

    await user.click(within(drawer).getByRole("tab", { name: /Tools/ }))
    expect(within(drawer).getByText("set_value")).toBeInTheDocument()
    expect(within(drawer).getByText("MCP · memory")).toBeInTheDocument()
  })

  it("shows the local file dropzone when no payload is embedded", async () => {
    embedPayload(null)
    render(<App />)
    expect(await screen.findByText("Explore an evaluation run")).toBeInTheDocument()
    expect(screen.getByText(/100% offline & local/)).toBeInTheDocument()
  })
})
