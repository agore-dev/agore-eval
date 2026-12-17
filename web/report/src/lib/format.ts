import type { Cell, ReportResult, Score } from "@/types/report"

/** Matches core.Cell.Label() in internal/core/types.go. */
export function cellLabel(cell: Cell): string {
  const parts: string[] = []
  if (cell.agent) parts.push(`agent=${cell.agent}`)
  if (cell.model) parts.push(`model=${cell.model}`)
  if (cell.skill && cell.skill !== "none") parts.push(`skill=${cell.skill}`)
  if (cell.mcp && cell.mcp !== "none") parts.push(`mcp=${cell.mcp}`)
  if (parts.length === 0) return cell.benchmark
  return parts.join(" ")
}

export function resultCellLabel(result: Pick<ReportResult, "cell" | "cell_label">): string {
  return result.cell_label || cellLabel(result.cell)
}

export function formatPercent(value: number | null | undefined, digits = 1): string {
  if (value == null || Number.isNaN(value)) return "—"
  return `${(value * 100).toFixed(digits)}%`
}

export function formatScore(value: number | null | undefined, digits = 1): string {
  if (value == null || Number.isNaN(value)) return "—"
  return (value * 100).toFixed(digits)
}

export function formatCost(value: number | null | undefined): string {
  if (value == null || Number.isNaN(value)) return "—"
  if (value === 0) return "$0.00"
  if (value < 0.0001) return `<$0.0001`
  if (value < 0.01) return `$${value.toFixed(5)}`
  return `$${value.toFixed(4)}`
}

export function formatLatency(ms: number | null | undefined): string {
  if (ms == null || Number.isNaN(ms)) return "—"
  if (ms < 1000) return `${Math.round(ms)} ms`
  return `${(ms / 1000).toFixed(ms < 10_000 ? 2 : 1)} s`
}

export function formatTokens(count: number | null | undefined): string {
  if (count == null || Number.isNaN(count)) return "—"
  if (count < 1000) return String(count)
  if (count < 1_000_000) return `${(count / 1000).toFixed(count < 10_000 ? 1 : 0)}k`
  return `${(count / 1_000_000).toFixed(1)}M`
}

export function formatDuration(startISO?: string, endISO?: string): string {
  if (!startISO) return "—"
  if (!endISO) return "running"
  const ms = new Date(endISO).getTime() - new Date(startISO).getTime()
  if (Number.isNaN(ms) || ms < 0) return "unknown"
  if (ms < 1000) return `${ms} ms`
  if (ms < 60_000) return `${(ms / 1000).toFixed(2)} s`
  const mins = Math.floor(ms / 60_000)
  const secs = ((ms % 60_000) / 1000).toFixed(1)
  return `${mins}m ${secs}s`
}

export function formatTimestamp(iso?: string): string {
  if (!iso) return "—"
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return new Intl.DateTimeFormat(undefined, {
    year: "numeric",
    month: "short",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  }).format(d)
}

/** Mean of non-skipped/pending scorer values for a single result (matches resultScore in Go). */
export function resultScore(result: Pick<ReportResult, "scores">): number | null {
  const scored = activeScores(result.scores)
  if (scored.length === 0) return null
  return scored.reduce((sum, s) => sum + (s.value || 0), 0) / scored.length
}

export function activeScores(scores?: Score[]): Score[] {
  return (scores ?? []).filter((s) => s.status !== "skipped" && s.status !== "pending")
}

export function firstLine(text?: string): string {
  if (!text) return ""
  const idx = text.indexOf("\n")
  return idx >= 0 ? text.slice(0, idx) : text
}

export function truncate(text: string, max: number): string {
  if (text.length <= max) return text
  return `${text.slice(0, max)}…`
}

/** Short human label for a cell_label like "agent=solver model=nova-fast". */
export function shortCellLabel(label: string): string {
  return label
    .split(" ")
    .map((part) => {
      const eq = part.indexOf("=")
      return eq >= 0 ? part.slice(eq + 1) : part
    })
    .join(" · ")
}
