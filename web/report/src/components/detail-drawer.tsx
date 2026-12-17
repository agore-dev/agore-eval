import { AlertTriangle, ArrowLeft, ArrowRight, Braces, FileText, GitCompare, ListChecks, MessagesSquare, Wrench } from "lucide-react"
import { useEffect, useMemo, useState } from "react"
import { CodeBlock } from "@/components/code-block"
import { CopyButton } from "@/components/copy-button"
import { ScoreBar } from "@/components/score-bar"
import { StatusBadge, StatusDot } from "@/components/status-badge"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Separator } from "@/components/ui/separator"
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import {
  formatCost,
  formatLatency,
  formatScore,
  formatTokens,
  resultCellLabel,
  resultScore,
} from "@/lib/format"
import { cn } from "@/lib/utils"
import {
  ScoreCard,
  SectionEmpty,
  ToolCallList,
  TurnTimeline,
  WorkspaceDiffList,
} from "@/components/detail-sections"
import type { ReportResult } from "@/types/report"

export function DetailDrawer({
  result,
  allResults,
  filteredResults,
  scopeLabel = "filtered view",
  onSelect,
  onClose,
}: {
  result: ReportResult | null
  allResults: ReportResult[]
  filteredResults: ReportResult[]
  scopeLabel?: string
  onSelect: (id: string) => void
  onClose: () => void
}) {
  const [tab, setTab] = useState("overview")

  const nav = useMemo(() => {
    if (!result) return { index: -1, prev: null as ReportResult | null, next: null as ReportResult | null }
    const index = filteredResults.findIndex((r) => r.id === result.id)
    return {
      index,
      prev: index > 0 ? filteredResults[index - 1] : null,
      next: index >= 0 && index < filteredResults.length - 1 ? filteredResults[index + 1] : null,
    }
  }, [result, filteredResults])

  const siblingTrials = useMemo(() => {
    if (!result) return []
    const label = resultCellLabel(result)
    return allResults
      .filter((r) => r.case_id === result.case_id && resultCellLabel(r) === label)
      .sort((a, b) => a.trial - b.trial)
  }, [result, allResults])

  useEffect(() => {
    if (!result) return
    const onKey = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null
      if (target?.tagName === "INPUT" || target?.tagName === "TEXTAREA" || target?.isContentEditable) return
      if (e.key === "ArrowLeft" && nav.prev) {
        e.preventDefault()
        onSelect(nav.prev.id)
      } else if (e.key === "ArrowRight" && nav.next) {
        e.preventDefault()
        onSelect(nav.next.id)
      }
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [result, nav.prev, nav.next, onSelect])

  const scores = result?.scores ?? []
  const turns = result?.turns ?? []
  const tools = result?.tools ?? []
  const diffs = result?.diff ?? []
  const score = result ? resultScore(result) : null
  const showAnswer = result?.answer && result.answer !== result.final

  return (
    <Sheet open={!!result} onOpenChange={(open) => !open && onClose()}>
      <SheetContent
        side="right"
        className="w-full max-w-full gap-0 overflow-hidden p-0 data-[side=right]:w-full data-[side=right]:sm:max-w-[640px] data-[side=right]:xl:max-w-[720px]"
        aria-label="Case Detail"
      >
        <h2 className="sr-only">Case Detail</h2>
        {result && (
          <>
            <SheetHeader className="gap-2 border-b border-border bg-card px-4 py-3.5 pr-12">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <SheetTitle className="truncate font-mono text-base font-semibold tracking-tight">
                      {result.case_id}
                    </SheetTitle>
                    <StatusBadge status={result.status} />
                  </div>
                  <SheetDescription className="truncate font-mono text-[11px]" title={resultCellLabel(result)}>
                    {resultCellLabel(result)}
                  </SheetDescription>
                </div>
                <div className="flex shrink-0 items-center gap-1">
                  <Button
                    type="button"
                    variant="outline"
                    size="icon-sm"
                    disabled={!nav.prev}
                    onClick={() => nav.prev && onSelect(nav.prev.id)}
                    aria-label="Previous result (Left arrow)"
                    title="Previous result (←)"
                  >
                    <ArrowLeft className="size-3.5" />
                  </Button>
                  <Button
                    type="button"
                    variant="outline"
                    size="icon-sm"
                    disabled={!nav.next}
                    onClick={() => nav.next && onSelect(nav.next.id)}
                    aria-label="Next result (Right arrow)"
                    title="Next result (→)"
                  >
                    <ArrowRight className="size-3.5" />
                  </Button>
                </div>
              </div>

              {siblingTrials.length > 1 && (
                <div className="flex flex-wrap items-center gap-1.5 pt-1" role="group" aria-label="Switch trial for this case and cell">
                  <span className="mr-1 text-[11px] text-muted-foreground">Trials:</span>
                  {siblingTrials.map((t) => (
                    <button
                      key={t.id}
                      type="button"
                      onClick={() => onSelect(t.id)}
                      aria-pressed={t.id === result.id}
                      aria-label={`Trial ${t.trial}: ${t.status}`}
                      className={cn(
                        "inline-flex h-6.5 items-center gap-1.5 rounded-md border px-2 text-[11px] font-medium transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring",
                        t.id === result.id
                          ? "border-primary/40 bg-accent text-accent-foreground"
                          : "border-border bg-background text-muted-foreground hover:bg-muted hover:text-foreground",
                      )}
                    >
                      <StatusDot status={t.status} className="size-1.5" />
                      Trial {t.trial}
                    </button>
                  ))}
                </div>
              )}

              {(result.tags?.length || result.session_path) && (
                <div className="flex flex-wrap items-center gap-2 text-[11px] text-muted-foreground">
                  {result.tags?.map((t) => (
                    <Badge key={t} variant="secondary" className="h-4.5 px-1.5 text-[10px] font-normal">
                      {t}
                    </Badge>
                  ))}
                  {result.session_path && (
                    <span className="ml-auto flex min-w-0 items-center gap-0.5 font-mono text-[10px]">
                      <span className="truncate" title={result.session_path}>{result.session_path}</span>
                      <CopyButton text={result.session_path} label="Copy session path" />
                    </span>
                  )}
                </div>
              )}
            </SheetHeader>

            <div className="scrollbar-thin flex-1 overflow-y-auto bg-background">
              <div className="grid grid-cols-3 divide-x divide-border border-b border-border bg-muted/25 sm:grid-cols-5">
                <MetricCell label="Mean score">
                  <div className="flex flex-col gap-1">
                    <span className="tabular text-sm font-semibold">{formatScore(score)}</span>
                    <ScoreBar value={score} showLabel={false} className="min-w-0" />
                  </div>
                </MetricCell>
                <MetricCell label="Latency">
                  <span className="tabular text-sm font-semibold">{formatLatency(result.usage?.latency_ms ?? 0)}</span>
                </MetricCell>
                <MetricCell label="Total cost" hint={result.usage?.judge_cost_usd ? `incl. ${formatCost(result.usage.judge_cost_usd)} judge` : undefined}>
                  <span className="tabular text-sm font-semibold">{formatCost(result.usage?.cost_usd ?? 0)}</span>
                </MetricCell>
                <MetricCell label="Tokens (in/out)" className="col-span-2 border-t border-border sm:col-span-1 sm:border-t-0">
                  <span className="tabular text-xs font-semibold">
                    {formatTokens(result.usage?.input_tokens ?? 0)} / {formatTokens(result.usage?.output_tokens ?? 0)}
                  </span>
                </MetricCell>
                <MetricCell label="Steps" className="border-t border-border sm:border-t-0">
                  <span className="tabular text-sm font-semibold">{result.usage?.steps ?? 0}</span>
                </MetricCell>
              </div>

              {result.error && (
                <div className="border-b border-status-error/25 bg-status-error-bg/60 px-4 py-3">
                  <div className="flex items-center justify-between gap-2">
                    <h3 className="flex items-center gap-1.5 text-xs font-semibold text-status-error">
                      <AlertTriangle className="size-3.5" />
                      Runtime Error
                    </h3>
                    <CopyButton text={result.error} label="Copy error" />
                  </div>
                  <pre className="scrollbar-thin mt-1.5 max-h-48 overflow-auto whitespace-pre-wrap break-words font-mono text-[11px] leading-relaxed text-foreground/90">
                    {result.error}
                  </pre>
                </div>
              )}

              <Tabs value={tab} onValueChange={(v) => setTab(String(v))} className="gap-0">
                <div className="sticky top-0 z-10 border-b border-border bg-background/95 px-3 pt-2 backdrop-blur-sm sm:px-4">
                  <TabsList
                    variant="line"
                    aria-label="Case detail sections"
                    className="scrollbar-thin h-9 w-full justify-start gap-2 overflow-x-auto p-0 [mask-image:linear-gradient(to_right,black_calc(100%-20px),transparent)] sm:gap-3 sm:[mask-image:none]"
                  >
                    <TabTrigger value="overview" icon={FileText} label="Overview" />
                    <TabTrigger value="scores" icon={ListChecks} label="Scores" count={scores.length} />
                    <TabTrigger value="turns" icon={MessagesSquare} label="Turns" count={turns.length} />
                    <TabTrigger value="tools" icon={Wrench} label="Tools" count={tools.length} />
                    <TabTrigger value="diff" icon={GitCompare} label="Workspace Diff" shortLabel="Diff" count={diffs.length} />
                    <TabTrigger value="json" icon={Braces} label="JSON" />
                  </TabsList>
                </div>

                <div className="p-4">
                  <TabsContent value="overview" className="space-y-3">
                    <CodeBlock title="Input" content={result.input} language="prompt" maxHeightClass="max-h-96" emptyText="No input recorded" />
                    <CodeBlock title="Final Output" content={result.final} language="output" maxHeightClass="max-h-96" emptyText="No final output (agent may have errored before responding)" />
                    {showAnswer && (
                      <CodeBlock title="Extracted Answer" content={result.answer} language="answer" maxHeightClass="max-h-64" />
                    )}
                    {nav.index >= 0 && (
                      <>
                        <Separator className="my-4" />
                        <p className="text-center text-[11px] text-muted-foreground" data-testid="drawer-scope-counter">
                          Result {nav.index + 1} of {filteredResults.length} in {scopeLabel} · use ← / → to step through trials
                        </p>
                      </>
                    )}
                  </TabsContent>

                  <TabsContent value="scores" className="space-y-2.5">
                    {scores.length === 0 ? (
                      <SectionEmpty icon={ListChecks} title="No scores" description="No graders ran on this result (or all graders were skipped)." />
                    ) : (
                      scores.map((s, i) => <ScoreCard key={`${s.grader_id}-${s.turn ?? 0}-${i}`} score={s} />)
                    )}
                  </TabsContent>

                  <TabsContent value="turns">
                    {turns.length === 0 ? (
                      <SectionEmpty icon={MessagesSquare} title="No recorded turns" description="Session messages were not captured for this result." />
                    ) : (
                      <TurnTimeline turns={turns} />
                    )}
                  </TabsContent>

                  <TabsContent value="tools">
                    {tools.length === 0 ? (
                      <SectionEmpty icon={Wrench} title="No tool calls" description="The agent completed without invoking any tools." />
                    ) : (
                      <ToolCallList tools={tools} />
                    )}
                  </TabsContent>

                  <TabsContent value="diff">
                    {diffs.length === 0 ? (
                      <SectionEmpty icon={GitCompare} title="No workspace changes" description="No files were added, modified, or deleted in the case workspace." />
                    ) : (
                      <WorkspaceDiffList diffs={diffs} />
                    )}
                  </TabsContent>

                  <TabsContent value="json">
                    <CodeBlock
                      title="Raw result payload"
                      content={JSON.stringify(result, null, 2)}
                      language="json"
                      maxHeightClass="max-h-[32rem]"
                      defaultWrap={false}
                    />
                  </TabsContent>
                </div>
              </Tabs>
            </div>
          </>
        )}
      </SheetContent>
    </Sheet>
  )
}

function MetricCell({
  label,
  hint,
  children,
  className,
}: {
  label: string
  hint?: string
  children: React.ReactNode
  className?: string
}) {
  return (
    <div className={cn("min-w-0 px-3 py-2.5", className)} title={hint}>
      <div className="truncate text-[10px] font-medium uppercase tracking-wider text-muted-foreground">{label}</div>
      <div className="mt-1 truncate text-foreground">{children}</div>
      {hint && <div className="truncate text-[9px] text-muted-foreground">{hint}</div>}
    </div>
  )
}

function TabTrigger({
  value,
  icon: Icon,
  label,
  shortLabel,
  count,
}: {
  value: string
  icon: typeof FileText
  label: string
  shortLabel?: string
  count?: number
}) {
  return (
    <TabsTrigger value={value} aria-label={label} className="h-8 flex-none gap-1 px-1 text-xs whitespace-nowrap after:bottom-[-1px] sm:gap-1.5">
      <Icon className="size-3.5" />
      {shortLabel ? (
        <>
          <span className="sm:hidden">{shortLabel}</span>
          <span className="hidden sm:inline">{label}</span>
        </>
      ) : (
        label
      )}
      {count !== undefined && (
        <span className="tabular rounded bg-muted px-1 text-[10px] text-muted-foreground group-data-active/tabs-trigger:bg-accent group-data-active/tabs-trigger:text-accent-foreground">
          {count}
        </span>
      )}
    </TabsTrigger>
  )
}
