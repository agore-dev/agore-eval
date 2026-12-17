import { useCallback, useEffect, useState } from "react"

export type ThemeMode = "light" | "dark" | "system"
const STORAGE_KEY = "agore-report-theme"

function systemPrefersDark(): boolean {
  return typeof window !== "undefined" && window.matchMedia("(prefers-color-scheme: dark)").matches
}

function applyTheme(mode: ThemeMode) {
  const dark = mode === "dark" || (mode === "system" && systemPrefersDark())
  document.documentElement.classList.toggle("dark", dark)
  document.documentElement.style.colorScheme = dark ? "dark" : "light"
}

export function useTheme() {
  const [mode, setModeState] = useState<ThemeMode>(() => {
    try {
      const stored = localStorage.getItem(STORAGE_KEY)
      if (stored === "light" || stored === "dark" || stored === "system") return stored
    } catch {
      // file:// in some browsers restricts localStorage; fall back to system.
    }
    return "system"
  })

  useEffect(() => {
    applyTheme(mode)
    if (mode !== "system") return
    const mq = window.matchMedia("(prefers-color-scheme: dark)")
    const onChange = () => applyTheme("system")
    mq.addEventListener("change", onChange)
    return () => mq.removeEventListener("change", onChange)
  }, [mode])

  const setMode = useCallback((next: ThemeMode) => {
    setModeState(next)
    try {
      localStorage.setItem(STORAGE_KEY, next)
    } catch {
      // ignore storage failures
    }
  }, [])

  const toggle = useCallback(() => {
    const isDark = document.documentElement.classList.contains("dark")
    setMode(isDark ? "light" : "dark")
  }, [setMode])

  return { mode, setMode, toggle, isDark: mode === "dark" || (mode === "system" && systemPrefersDark()) }
}
