import { FileJson, FileUp, LockKeyhole, UploadCloud } from "lucide-react"
import { useRef, useState } from "react"
import { AgoreMark } from "@/components/brand-mark"
import { Button } from "@/components/ui/button"
import { Card } from "@/components/ui/card"
import { cn } from "@/lib/utils"

export function Onboarding({
  onOpenFiles,
  error,
}: {
  onOpenFiles: (files: FileList) => void
  error?: string | null
}) {
  const inputRef = useRef<HTMLInputElement>(null)
  const [dragging, setDragging] = useState(false)

  return (
    <div className="flex min-h-screen flex-col bg-background">
      <header className="border-b border-border/80 px-6 py-4">
        <div className="mx-auto flex max-w-5xl items-center gap-2">
          <AgoreMark className="size-6" />
          <span className="text-sm font-semibold tracking-tight">Agore Eval Report</span>
        </div>
      </header>
      <main className="mx-auto flex w-full max-w-3xl flex-1 flex-col justify-center px-6 py-12">
        <div className="mb-8 text-center">
          <h1 className="text-2xl font-semibold tracking-tight text-foreground">Explore an evaluation run</h1>
          <p className="mx-auto mt-2 max-w-xl text-sm leading-relaxed text-muted-foreground">
            Open a self-contained <code className="font-mono text-foreground">report.html</code> or raw run artifacts to inspect cell comparisons, score distributions, and per-trial evidence.
          </p>
        </div>

        <Card
          onDragOver={(e) => {
            e.preventDefault()
            setDragging(true)
          }}
          onDragLeave={() => setDragging(false)}
          onDrop={(e) => {
            e.preventDefault()
            setDragging(false)
            if (e.dataTransfer.files.length) onOpenFiles(e.dataTransfer.files)
          }}
          className={cn(
            "items-center gap-4 rounded-2xl border-2 border-dashed p-10 text-center shadow-none transition-colors",
            dragging ? "border-primary bg-accent/50" : "border-border bg-card",
          )}
        >
          <div className="flex size-12 items-center justify-center rounded-xl bg-muted text-muted-foreground">
            <UploadCloud className="size-6" />
          </div>
          <div>
            <h2 className="text-sm font-medium text-foreground">Drag & drop report files here</h2>
            <p className="mt-1 text-xs text-muted-foreground">report.html · report payload .json · or run.json + results.jsonl together</p>
          </div>
          <input
            ref={inputRef}
            type="file"
            multiple
            accept=".html,.htm,.json,.jsonl"
            className="sr-only"
            aria-label="Choose report files"
            onChange={(e) => {
              if (e.target.files?.length) onOpenFiles(e.target.files)
              e.target.value = ""
            }}
          />
          <Button type="button" onClick={() => inputRef.current?.click()} className="gap-1.5">
            <FileUp className="size-4" />
            Choose files
          </Button>
          {error && (
            <p role="alert" className="max-w-md rounded-lg bg-status-failed-bg px-3 py-2 text-xs leading-relaxed text-status-failed">
              {error}
            </p>
          )}
        </Card>

        <div className="mt-6 grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="flex items-start gap-2.5 rounded-lg border border-border/70 p-3 text-xs text-muted-foreground">
            <LockKeyhole className="mt-0.5 size-4 shrink-0 text-status-passed" />
            <p><span className="font-medium text-foreground">100% offline & local.</span> Files are parsed in your browser and never sent over the network.</p>
          </div>
          <div className="flex items-start gap-2.5 rounded-lg border border-border/70 p-3 text-xs text-muted-foreground">
            <FileJson className="mt-0.5 size-4 shrink-0 text-primary" />
            <p><span className="font-medium text-foreground">CLI export:</span> <code className="font-mono">agore-eval report latest --format html -o report.html</code></p>
          </div>
        </div>
      </main>
    </div>
  )
}
