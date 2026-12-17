import { useCallback, useEffect, useRef, useState } from "react"
import { readEmbeddedPayload, readReportFiles, ReportParseError } from "@/lib/payload"
import type { ReportPayload } from "@/types/report"

export type ReportDataState =
  | { status: "loading" }
  | { status: "empty" }
  | { status: "error"; error: string }
  | { status: "ready"; payload: ReportPayload; source: "embedded" | "file" | "sample" }

export function useReportData() {
  const embeddedRef = useRef<ReportPayload | null>(null)
  const [state, setState] = useState<ReportDataState>({ status: "loading" })

  useEffect(() => {
    let cancelled = false
    try {
      const embedded = readEmbeddedPayload()
      if (embedded) {
        embeddedRef.current = embedded
        setState({ status: "ready", payload: embedded, source: "embedded" })
        return
      }
    } catch (err) {
      if (!cancelled) {
        setState({
          status: "error",
          error: err instanceof Error ? err.message : String(err),
        })
      }
      return
    }

    // Standalone dev server convenience: load the real generated fixture payload.
    // Never attempted under file:// or in production builds.
    if (import.meta.env.DEV && window.location.protocol !== "file:") {
      fetch("./sample-report.json")
        .then(async (res) => {
          if (!res.ok) throw new Error(`HTTP ${res.status}`)
          return res.json()
        })
        .then((json) => {
          if (cancelled) return
          const payload = readPayloadObject(json)
          setState({ status: "ready", payload, source: "sample" })
        })
        .catch(() => {
          if (!cancelled) setState({ status: "empty" })
        })
    } else {
      setState({ status: "empty" })
    }

    return () => {
      cancelled = true
    }
  }, [])

  const loadFiles = useCallback(async (files: FileList | File[]) => {
    setState({ status: "loading" })
    try {
      const payload = await readReportFiles(files)
      setState({ status: "ready", payload, source: "file" })
      return true
    } catch (err) {
      setState({
        status: "error",
        error: err instanceof ReportParseError || err instanceof Error ? err.message : String(err),
      })
      return false
    }
  }, [])

  const loadPayload = useCallback((payload: ReportPayload, source: "embedded" | "file" | "sample" = "file") => {
    setState({ status: "ready", payload, source })
  }, [])

  const resetEmbedded = useCallback(() => {
    if (embeddedRef.current) {
      setState({ status: "ready", payload: embeddedRef.current, source: "embedded" })
    } else {
      setState({ status: "empty" })
    }
  }, [])

  return { state, loadFiles, loadPayload, resetEmbedded, hasEmbedded: () => embeddedRef.current !== null }
}

function readPayloadObject(json: unknown): ReportPayload {
  if (
    !json ||
    typeof json !== "object" ||
    !("run" in json) ||
    !("total" in json) ||
    !("results" in json) ||
    !Array.isArray((json as ReportPayload).results)
  ) {
    throw new ReportParseError("Invalid sample payload")
  }
  return json as ReportPayload
}
