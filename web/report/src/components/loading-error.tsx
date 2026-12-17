import { AlertCircle, RotateCcw } from "lucide-react"
import { AgoreMark } from "@/components/brand-mark"
import { Button } from "@/components/ui/button"
import { Card } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"

export function DashboardSkeleton() {
  return (
    <div className="min-h-screen bg-background" aria-busy="true" aria-label="Loading evaluation report">
      <header className="border-b border-border px-6 py-4">
        <div className="mx-auto flex max-w-[1480px] items-center gap-2">
          <AgoreMark className="size-6 animate-pulse" />
          <Skeleton className="h-4 w-40" />
        </div>
      </header>
      <main className="mx-auto max-w-[1480px] space-y-5 px-4 py-6 md:px-6">
        <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
          {Array.from({ length: 6 }).map((_, i) => (
            <Card key={i} className="gap-3 p-3.5 shadow-none">
              <Skeleton className="h-3 w-20" />
              <Skeleton className="h-7 w-24" />
              <Skeleton className="h-1.5 w-full" />
            </Card>
          ))}
        </div>
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
          <Card className="p-4 shadow-none lg:col-span-7">
            <Skeleton className="h-4 w-36" />
            <Skeleton className="mt-4 h-52 w-full" />
          </Card>
          <Card className="p-4 shadow-none lg:col-span-5">
            <Skeleton className="h-4 w-36" />
            <Skeleton className="mt-4 h-52 w-full" />
          </Card>
        </div>
        <Card className="p-4 shadow-none">
          <Skeleton className="h-4 w-28" />
          <div className="mt-4 space-y-2">
            {Array.from({ length: 6 }).map((_, i) => (
              <Skeleton key={i} className="h-8 w-full" />
            ))}
          </div>
        </Card>
      </main>
    </div>
  )
}

export function ErrorState({
  message,
  onRetry,
  onResetEmbedded,
}: {
  message: string
  onRetry: () => void
  onResetEmbedded?: () => void
}) {
  return (
    <div className="flex min-h-screen items-center justify-center bg-background px-6">
      <Card className="w-full max-w-lg gap-4 rounded-xl border-status-failed/30 p-6 shadow-none" role="alert">
        <div className="flex items-start gap-3">
          <div className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-status-failed-bg text-status-failed">
            <AlertCircle className="size-5" />
          </div>
          <div>
            <h1 className="text-sm font-semibold text-foreground">Could not load evaluation report</h1>
            <p className="mt-1.5 whitespace-pre-wrap text-xs leading-relaxed text-muted-foreground">{message}</p>
          </div>
        </div>
        <div className="flex flex-wrap gap-2 pl-12">
          <Button type="button" size="sm" onClick={onRetry} className="gap-1.5">
            <RotateCcw className="size-3.5" />
            Open another file
          </Button>
          {onResetEmbedded && (
            <Button type="button" variant="outline" size="sm" onClick={onResetEmbedded}>
              Back to embedded report
            </Button>
          )}
        </div>
      </Card>
    </div>
  )
}
