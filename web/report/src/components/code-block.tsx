import { WrapText } from "lucide-react"
import { useState } from "react"
import { CopyButton } from "@/components/copy-button"
import { Button } from "@/components/ui/button"
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty"
import { cn } from "@/lib/utils"

export function CodeBlock({
  title,
  content,
  language = "text",
  maxHeightClass = "max-h-80",
  emptyText = "Empty",
  defaultWrap = true,
  className,
}: {
  title?: string
  content?: string | null
  language?: string
  maxHeightClass?: string
  emptyText?: string
  defaultWrap?: boolean
  className?: string
}) {
  const [wrap, setWrap] = useState(defaultWrap)
  const text = content ?? ""

  return (
    <section className={cn("overflow-hidden rounded-lg border border-border bg-card", className)}>
      {(title || text) && (
        <div className="flex items-center justify-between gap-2 border-b border-border/70 bg-muted/40 px-3 py-1.5">
          <div className="flex items-center gap-2">
            {title && <h4 className="text-xs font-medium text-foreground">{title}</h4>}
            {text && <span className="text-[10px] uppercase tracking-wide text-muted-foreground">{language}</span>}
          </div>
          {text && (
            <div className="flex items-center gap-0.5">
              <Button
                type="button"
                variant="ghost"
                size="icon-xs"
                aria-label={wrap ? "Disable line wrap" : "Enable line wrap"}
                aria-pressed={wrap}
                onClick={() => setWrap((w) => !w)}
                className={cn("text-muted-foreground", wrap && "bg-accent text-accent-foreground")}
              >
                <WrapText className="size-3.5" />
              </Button>
              <CopyButton text={text} label={`Copy ${title ?? "content"}`} />
            </div>
          )}
        </div>
      )}
      {text ? (
        <pre
          className={cn(
            "scrollbar-thin overflow-auto p-3 font-mono text-xs leading-relaxed text-foreground/90",
            maxHeightClass,
            wrap ? "whitespace-pre-wrap break-words" : "whitespace-pre",
          )}
        >
          {text}
        </pre>
      ) : (
        <Empty className="min-h-20 gap-1 border-0 p-4">
          <EmptyHeader>
            <EmptyTitle className="text-xs font-normal text-muted-foreground">{emptyText}</EmptyTitle>
            <EmptyDescription className="sr-only">{title ?? "Content"} is empty</EmptyDescription>
          </EmptyHeader>
        </Empty>
      )}
    </section>
  )
}
