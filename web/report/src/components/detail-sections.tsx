import { ChevronDown, FileDiff, TerminalSquare, Wrench } from "lucide-react"
import { useState } from "react"
import { CodeBlock } from "@/components/code-block"
import { ScoreBar } from "@/components/score-bar"
import { Badge } from "@/components/ui/badge"
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible"
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty"
import { formatCost, formatPercent } from "@/lib/format"
import { diffLines } from "@/lib/diff"
import { cn } from "@/lib/utils"
import type { Score, ToolCall, Turn, WorkspaceDiff } from "@/types/report"

export function ScoreCard({ score }: { score: Score }) {
  const label = score.label || (score.status === "error" ? "error" : score.value >= 0.5 ? "pass" : "fail")
  const labelCls =
    label === "pass"
      ? "bg-status-passed-bg text-status-passed"
      : label === "error"
        ? "bg-status-error-bg text-status-error"
        : label === "skipped" || label === "pending"
          ? "bg-status-skipped-bg text-status-skipped"
          : "bg-status-failed-bg text-status-failed"

  return (
    <article className="rounded-lg border border-border bg-card p-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <h4 className="font-mono text-xs font-semibold text-foreground">{score.grader_id}</h4>
          <span className={cn("rounded px-1.5 py-0.5 text-[10px] font-medium", labelCls)}>{label}</span>
        </div>
        <ScoreBar value={score.status === "skipped" ? null : score.value} className="w-32 justify-end" />
      </div>
      <div className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-[10px] text-muted-foreground">
        <span>{score.kind}</span>
        {score.dimension && <span>dimension: {score.dimension}</span>}
        {score.turn ? <span>turn {score.turn}</span> : null}
        {score.status && <span>status: {score.status}</span>}
        {typeof score.confidence === "number" && score.confidence > 0 && (
          <span>confidence: {formatPercent(score.confidence, 0)}</span>
        )}
        {typeof score.cost_usd === "number" && score.cost_usd > 0 && <span>judge cost: {formatCost(score.cost_usd)}</span>}
      </div>
      {score.rationale && (
        <p className="mt-2 whitespace-pre-wrap rounded-md bg-muted/50 p-2.5 text-xs leading-relaxed text-foreground/90">
          {score.rationale}
        </p>
      )}
      {score.evidence && score.evidence.length > 0 && (
        <ul className="mt-2 space-y-1 border-l-2 border-border pl-3 text-xs text-muted-foreground">
          {score.evidence.map((ev, i) => (
            <li key={i} className="whitespace-pre-wrap break-words">
              {ev}
            </li>
          ))}
        </ul>
      )}
    </article>
  )
}

export function TurnTimeline({ turns }: { turns: Turn[] }) {
  return (
    <ol className="relative space-y-4 border-l border-border pl-4">
      {turns.map((t) => (
        <li key={t.index} className="relative">
          <span className="absolute -left-[21px] top-1 size-2.5 rounded-full border-2 border-background bg-primary" aria-hidden="true" />
          <h4 className="mb-1.5 text-xs font-semibold text-foreground">Turn {t.index}</h4>
          <div className="space-y-2">
            <CodeBlock title="User" content={t.input} language="prompt" maxHeightClass="max-h-64" emptyText="No user input recorded" />
            <CodeBlock title="Assistant" content={t.final} language="output" maxHeightClass="max-h-64" emptyText="No assistant output recorded" />
          </div>
        </li>
      ))}
    </ol>
  )
}

function parseToolName(name: string): { server: string | null; tool: string } {
  if (name.startsWith("mcp:")) {
    const rest = name.slice(4)
    const slash = rest.indexOf("/")
    if (slash > 0) return { server: rest.slice(0, slash), tool: rest.slice(slash + 1) }
  }
  return { server: null, tool: name }
}

function ToolCallCard({ call, index }: { call: ToolCall; index: number }) {
  const [open, setOpen] = useState(index < 3)
  const { server, tool } = parseToolName(call.name)
  const hasError = call.status === "error" || call.status === "failed"

  return (
    <Collapsible open={open} onOpenChange={setOpen} className="rounded-lg border border-border bg-card">
      <CollapsibleTrigger className="flex w-full items-center gap-2 px-3 py-2.5 text-left outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring">
        <Wrench className="size-3.5 shrink-0 text-muted-foreground" />
        <span className="min-w-0 flex-1 truncate font-mono text-xs font-medium text-foreground">{tool}</span>
        {server && (
          <Badge variant="outline" className="h-4.5 border-primary/30 bg-accent px-1.5 text-[10px] text-accent-foreground">
            MCP · {server}
          </Badge>
        )}
        {call.turn ? <span className="text-[10px] text-muted-foreground">turn {call.turn}</span> : null}
        {call.status && (
          <Badge variant={hasError ? "destructive" : "secondary"} className="h-4.5 px-1.5 text-[10px]">
            {call.status}
          </Badge>
        )}
        <ChevronDown className={cn("size-3.5 shrink-0 text-muted-foreground transition-transform", open && "rotate-180")} />
      </CollapsibleTrigger>
      <CollapsibleContent className="space-y-2 border-t border-border/70 p-2.5">
        <CodeBlock title="Arguments" content={JSON.stringify(call.args ?? {}, null, 2)} language="json" maxHeightClass="max-h-56" />
        <CodeBlock
          title="Result"
          content={call.result && Object.keys(call.result).length > 0 ? JSON.stringify(call.result, null, 2) : ""}
          language="json"
          maxHeightClass="max-h-64"
          emptyText="No tool result recorded"
        />
      </CollapsibleContent>
    </Collapsible>
  )
}

export function ToolCallList({ tools }: { tools: ToolCall[] }) {
  return (
    <div className="space-y-2">
      {tools.map((call, i) => (
        <ToolCallCard key={call.id ?? `${call.name}-${i}`} call={call} index={i} />
      ))}
    </div>
  )
}

function DiffFileCard({ diff }: { diff: WorkspaceDiff }) {
  const [open, setOpen] = useState(true)
  const computed = diffLines(diff.before ?? "", diff.after ?? "")
  const op = diff.op || (diff.before ? (diff.after ? "modified" : "deleted") : "added")

  return (
    <Collapsible open={open} onOpenChange={setOpen} className="overflow-hidden rounded-lg border border-border bg-card">
      <CollapsibleTrigger className="flex w-full items-center gap-2 bg-muted/40 px-3 py-2 text-left outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring">
        <FileDiff className="size-3.5 shrink-0 text-muted-foreground" />
        <Badge variant="outline" className="h-4.5 px-1.5 font-mono text-[10px] uppercase">
          {op}
        </Badge>
        <span className="min-w-0 flex-1 truncate font-mono text-xs text-foreground" title={diff.path}>
          {diff.path}
        </span>
        <span className="tabular text-[10px] font-medium text-status-passed">+{computed.added}</span>
        <span className="tabular text-[10px] font-medium text-status-failed">−{computed.removed}</span>
        <ChevronDown className={cn("size-3.5 shrink-0 text-muted-foreground transition-transform", open && "rotate-180")} />
      </CollapsibleTrigger>
      <CollapsibleContent>
        {computed.lines.length === 0 ? (
          <p className="px-3 py-4 text-center text-xs text-muted-foreground">No textual content changes recorded.</p>
        ) : (
          <div className="scrollbar-thin overflow-x-auto border-t border-border/70 font-mono text-[11px] leading-5">
            <table className="w-full border-collapse">
              <tbody>
                {computed.lines.map((line, i) =>
                  line.type === "collapse" ? (
                    <tr key={i} className="bg-muted/40 text-muted-foreground">
                      <td colSpan={3} className="px-3 py-1 text-center text-[10px] italic">
                        ⋯ {line.text} ⋯
                      </td>
                    </tr>
                  ) : (
                    <tr
                      key={i}
                      className={cn(
                        line.type === "add" && "bg-status-passed-bg/70",
                        line.type === "remove" && "bg-status-failed-bg/70",
                      )}
                    >
                      <td className="tabular w-10 select-none border-r border-border/40 px-1.5 text-right text-[10px] text-muted-foreground/70">
                        {line.oldLine ?? ""}
                      </td>
                      <td className="tabular w-10 select-none border-r border-border/40 px-1.5 text-right text-[10px] text-muted-foreground/70">
                        {line.newLine ?? ""}
                      </td>
                      <td className="whitespace-pre px-2">
                        <span
                          className={cn(
                            "mr-2 inline-block w-2 select-none",
                            line.type === "add" && "text-status-passed",
                            line.type === "remove" && "text-status-failed",
                          )}
                          aria-hidden="true"
                        >
                          {line.type === "add" ? "+" : line.type === "remove" ? "−" : " "}
                        </span>
                        <span className="text-foreground/90">{line.text || " "}</span>
                      </td>
                    </tr>
                  ),
                )}
              </tbody>
            </table>
          </div>
        )}
      </CollapsibleContent>
    </Collapsible>
  )
}

export function WorkspaceDiffList({ diffs }: { diffs: WorkspaceDiff[] }) {
  return (
    <div className="space-y-3">
      {diffs.map((d, i) => (
        <DiffFileCard key={`${d.path}-${i}`} diff={d} />
      ))}
    </div>
  )
}

export function SectionEmpty({ title, description, icon: Icon = TerminalSquare }: { title: string; description: string; icon?: typeof TerminalSquare }) {
  return (
    <Empty className="min-h-36 border border-dashed border-border">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <Icon />
        </EmptyMedia>
        <EmptyTitle className="text-xs">{title}</EmptyTitle>
        <EmptyDescription className="text-xs">{description}</EmptyDescription>
      </EmptyHeader>
    </Empty>
  )
}
