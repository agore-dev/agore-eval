import { Filter, RotateCcw, Search, SlidersHorizontal, X } from "lucide-react"
import { useEffect, useMemo, useRef } from "react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Kbd } from "@/components/ui/kbd"
import { Label } from "@/components/ui/label"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Separator } from "@/components/ui/separator"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { cn } from "@/lib/utils"
import { countActiveFilterDimensions } from "@/lib/metrics"
import type { FilterState, ReportPayload, StatusFilter } from "@/types/report"

interface DimensionOption {
  key: "agents" | "models" | "skills" | "mcps" | "benchmarks"
  label: string
  values: string[]
}

export function FilterBar({
  payload,
  filters,
  onChange,
  onReset,
  resultCount,
}: {
  payload: ReportPayload
  filters: FilterState
  onChange: (patch: Partial<FilterState>) => void
  onReset: () => void
  resultCount: number
}) {
  const searchRef = useRef<HTMLInputElement>(null)
  const activeCount = countActiveFilterDimensions(filters)

  const options = useMemo(() => {
    const statusCounts: Record<StatusFilter, number> = {
      all: payload.results.length,
      passed: 0,
      failed: 0,
      error: 0,
      skipped: 0,
    }
    const cells = new Set<string>()
    const tags = new Set<string>()
    const trials = new Set<number>()
    const agents = new Set<string>()
    const models = new Set<string>()
    const skills = new Set<string>()
    const mcps = new Set<string>()
    const benchmarks = new Set<string>()
    const scorers = new Set<string>()

    for (const r of payload.results) {
      if (r.status === "passed" || r.status === "failed" || r.status === "error" || r.status === "skipped") {
        statusCounts[r.status]++
      }
      cells.add(r.cell_label || r.cell.benchmark)
      for (const t of r.tags ?? []) tags.add(t)
      if (r.trial > 0) trials.add(r.trial)
      if (r.cell.agent) agents.add(r.cell.agent)
      if (r.cell.model) models.add(r.cell.model)
      if (r.cell.skill && r.cell.skill !== "none") skills.add(r.cell.skill)
      if (r.cell.mcp && r.cell.mcp !== "none") mcps.add(r.cell.mcp)
      if (r.cell.benchmark) benchmarks.add(r.cell.benchmark)
      for (const s of r.scores ?? []) scorers.add(s.grader_id)
    }
    if (skills.size > 0) skills.add("none")
    if (mcps.size > 0) mcps.add("none")

    const allDimensions: DimensionOption[] = [
      { key: "agents", label: "Agent", values: [...agents].sort() },
      { key: "models", label: "Model", values: [...models].sort() },
      { key: "skills", label: "Skill", values: [...skills].sort() },
      { key: "mcps", label: "MCP", values: [...mcps].sort() },
      { key: "benchmarks", label: "Benchmark", values: [...benchmarks].sort() },
    ]
    const dimensions = allDimensions.filter((d) => d.values.length > 0)

    return {
      statusCounts,
      cells: [...cells].sort(),
      tags: [...tags].sort(),
      trials: [...trials].sort((a, b) => a - b),
      dimensions,
      scorers: [...scorers].sort(),
    }
  }, [payload.results])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null
      const typing = target?.tagName === "INPUT" || target?.tagName === "TEXTAREA" || target?.isContentEditable
      if ((e.key === "/" && !typing) || ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k")) {
        e.preventDefault()
        searchRef.current?.focus()
        searchRef.current?.select()
      } else if (e.key === "Escape" && document.activeElement === searchRef.current && filters.keyword) {
        onChange({ keyword: "" })
      }
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [filters.keyword, onChange])

  const dimensionActiveCount = options.dimensions.reduce((n, d) => n + filters[d.key].length, 0) + (filters.scorer ? 1 : 0)

  return (
    <div className="sticky top-13 z-30 border-b border-border/80 bg-background/90 backdrop-blur-md supports-backdrop-filter:bg-background/80">
      <div className="px-4 py-2.5 md:px-6">
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative min-w-52 flex-1 sm:max-w-xs">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
            <Input
              id="filter-keyword"
              ref={searchRef}
              type="search"
              value={filters.keyword}
              onChange={(e) => onChange({ keyword: e.target.value })}
              placeholder="Search cases, outputs, errors, tools…"
              aria-label="Search results by keyword"
              className="h-8 pl-8 pr-12 text-xs"
            />
            <Kbd className="pointer-events-none absolute right-2 top-1/2 -translate-y-1/2">/</Kbd>
          </div>

          <div
            id="filter-status"
            role="group"
            aria-label="Filter by status"
            className="flex items-center gap-0.5 rounded-lg border border-border bg-muted/50 p-0.5"
          >
            {(["all", "passed", "failed", "error", "skipped"] as StatusFilter[]).map((st) => {
              const active = filters.status === st
              const count = options.statusCounts[st]
              return (
                <button
                  key={st}
                  type="button"
                  aria-pressed={active}
                  onClick={() => onChange({ status: st })}
                  className={cn(
                    "inline-flex h-6.5 items-center gap-1 rounded-md px-2 text-xs font-medium capitalize transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    active
                      ? st === "failed" || st === "error"
                        ? "bg-card text-status-failed shadow-sm"
                        : "bg-card text-foreground shadow-sm"
                      : "text-muted-foreground hover:text-foreground",
                  )}
                >
                  {st === "all" ? "All" : st === "error" ? "Errors" : `${st.charAt(0).toUpperCase()}${st.slice(1)}`}
                  <span className={cn("tabular text-[10px]", active ? "text-foreground/70" : "text-muted-foreground/70")}>
                    {count}
                  </span>
                </button>
              )
            })}
          </div>

          <Select
            value={filters.cells[0] ?? "__all__"}
            items={[
              { value: "__all__", label: `All cells (${options.cells.length})` },
              ...options.cells.map((c) => ({ value: c, label: c })),
            ]}
            onValueChange={(v) => onChange({ cells: !v || v === "__all__" ? [] : [String(v)] })}
          >
            <SelectTrigger id="filter-cell" size="sm" className="max-w-56 text-xs" aria-label="Filter by evaluation cell">
              <SelectValue placeholder="All cells" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="__all__">All cells ({options.cells.length})</SelectItem>
              {options.cells.map((c) => (
                <SelectItem key={c} value={c} className="font-mono text-xs">
                  {c}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>

          {options.tags.length > 0 && (
            <Select
              value={filters.tags[0] ?? "__all__"}
              items={[{ value: "__all__", label: "All tags" }, ...options.tags.map((t) => ({ value: t, label: t }))]}
              onValueChange={(v) => onChange({ tags: !v || v === "__all__" ? [] : [String(v)] })}
            >
              <SelectTrigger id="filter-tag" size="sm" className="text-xs" aria-label="Filter by tag">
                <SelectValue placeholder="All tags" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="__all__">All tags</SelectItem>
                {options.tags.map((t) => (
                  <SelectItem key={t} value={t}>
                    {t}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}

          {options.trials.length > 1 && (
            <Select
              value={filters.trial === null ? "__all__" : String(filters.trial)}
              items={[{ value: "__all__", label: "All trials" }, ...options.trials.map((t) => ({ value: String(t), label: `Trial ${t}` }))]}
              onValueChange={(v) => onChange({ trial: !v || v === "__all__" ? null : Number(v) })}
            >
              <SelectTrigger id="filter-trial" size="sm" className="text-xs" aria-label="Filter by trial">
                <SelectValue placeholder="All trials" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="__all__">All trials</SelectItem>
                {options.trials.map((t) => (
                  <SelectItem key={t} value={String(t)}>
                    Trial {t}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}

          {(options.dimensions.length > 0 || options.scorers.length > 0) && (
            <Popover>
              <PopoverTrigger
                render={
                  <Button type="button" variant="outline" size="sm" className="gap-1.5 text-xs" aria-label="More dimension filters" />
                }
              >
                <SlidersHorizontal className="size-3.5" />
                Dimensions
                {dimensionActiveCount > 0 && (
                  <Badge variant="secondary" className="h-4 min-w-4 px-1 text-[10px]">
                    {dimensionActiveCount}
                  </Badge>
                )}
              </PopoverTrigger>
              <PopoverContent align="end" className="w-72 space-y-3 p-3">
                <div className="flex items-center gap-1.5 text-xs font-medium">
                  <Filter className="size-3.5" />
                  Matrix & scorer dimensions
                </div>
                <Separator />
                {options.dimensions.map((dim) => (
                  <div key={dim.key} className="space-y-1">
                    <Label className="text-xs text-muted-foreground">{dim.label}</Label>
                    <Select
                      value={filters[dim.key][0] ?? "__all__"}
                      items={[
                        { value: "__all__", label: `All ${dim.label.toLowerCase()}s` },
                        ...dim.values.map((v) => ({ value: v, label: v })),
                      ]}
                      onValueChange={(v) => onChange({ [dim.key]: !v || v === "__all__" ? [] : [String(v)] })}
                    >
                      <SelectTrigger size="sm" className="w-full text-xs" aria-label={`Filter by ${dim.label}`}>
                        <SelectValue placeholder={`All ${dim.label.toLowerCase()}s`} />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="__all__">All {dim.label.toLowerCase()}s</SelectItem>
                        {dim.values.map((v) => (
                          <SelectItem key={v} value={v}>
                            {v}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                ))}
                {options.scorers.length > 0 && (
                  <div className="space-y-1">
                    <Label className="text-xs text-muted-foreground">Scorer</Label>
                    <Select
                      value={filters.scorer ?? "__all__"}
                      items={[{ value: "__all__", label: "All scorers" }, ...options.scorers.map((s) => ({ value: s, label: s }))]}
                      onValueChange={(v) => onChange({ scorer: !v || v === "__all__" ? null : String(v) })}
                    >
                      <SelectTrigger size="sm" className="w-full text-xs" aria-label="Filter by scorer">
                        <SelectValue placeholder="All scorers" />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="__all__">All scorers</SelectItem>
                        {options.scorers.map((s) => (
                          <SelectItem key={s} value={s}>
                            {s}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                )}
              </PopoverContent>
            </Popover>
          )}

          <div className="ml-auto flex items-center gap-1.5">
            <span className="tabular hidden text-xs text-muted-foreground sm:inline" aria-live="polite">
              {resultCount} / {payload.results.length}
            </span>
            {activeCount > 0 && (
              <Tooltip>
                <TooltipTrigger
                  render={
                    <Button type="button" variant="ghost" size="sm" onClick={onReset} className="gap-1 text-xs text-muted-foreground" />
                  }
                >
                  <RotateCcw className="size-3.5" />
                  Reset
                </TooltipTrigger>
                <TooltipContent>Clear all filters (Esc)</TooltipContent>
              </Tooltip>
            )}
          </div>
        </div>

        {activeCount > 0 && (
          <div className="mt-2 flex flex-wrap items-center gap-1.5" aria-label="Active filters">
            {filters.keyword.trim() && (
              <FilterChip label={`Search: "${filters.keyword.trim()}"`} onClear={() => onChange({ keyword: "" })} />
            )}
            {filters.status !== "all" && <FilterChip label={`Status: ${filters.status}`} onClear={() => onChange({ status: "all" })} />}
            {filters.caseId && <FilterChip label={`Case: ${filters.caseId}`} onClear={() => onChange({ caseId: null })} />}
            {filters.cells.map((c) => (
              <FilterChip key={c} label={c} onClear={() => onChange({ cells: filters.cells.filter((x) => x !== c) })} />
            ))}
            {options.dimensions.flatMap((dim) =>
              filters[dim.key].map((v) => (
                <FilterChip
                  key={`${dim.key}:${v}`}
                  label={`${dim.label}: ${v}`}
                  onClear={() => onChange({ [dim.key]: filters[dim.key].filter((x) => x !== v) })}
                />
              )),
            )}
            {filters.tags.map((t) => (
              <FilterChip key={t} label={`Tag: ${t}`} onClear={() => onChange({ tags: filters.tags.filter((x) => x !== t) })} />
            ))}
            {filters.trial !== null && <FilterChip label={`Trial ${filters.trial}`} onClear={() => onChange({ trial: null })} />}
            {filters.scorer && <FilterChip label={`Scorer: ${filters.scorer}`} onClear={() => onChange({ scorer: null })} />}
            {filters.scoreRange && (
              <FilterChip
                label={`Score ${Math.round(filters.scoreRange[0] * 100)}–${Math.round(filters.scoreRange[1] * 100)}`}
                onClear={() => onChange({ scoreRange: null })}
              />
            )}
          </div>
        )}
      </div>
    </div>
  )
}

function FilterChip({ label, onClear }: { label: string; onClear: () => void }) {
  return (
    <span className="inline-flex max-w-72 items-center gap-1 rounded-md border border-border bg-muted/60 pl-2 pr-0.5 py-0.5 text-[11px] text-foreground/90">
      <span className="truncate">{label}</span>
      <button
        type="button"
        onClick={onClear}
        aria-label={`Remove filter ${label}`}
        className="rounded p-0.5 text-muted-foreground transition-colors hover:bg-background hover:text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
      >
        <X className="size-3" />
      </button>
    </span>
  )
}
