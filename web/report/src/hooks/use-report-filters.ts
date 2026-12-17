import { useCallback, useEffect, useRef, useState } from "react"
import { emptyFilters } from "@/lib/metrics"
import { DEFAULT_NAV, filtersToHash, parseHash, sameNavigation, type NavigationState } from "@/lib/url-state"
import type { FilterState, SortState } from "@/types/report"

const DEFAULT_SORT: SortState = { field: "status", direction: "asc" }

export function useReportFilters() {
  const initial = useRef(parseHash(typeof window !== "undefined" ? window.location.hash : ""))
  const [filters, setFiltersState] = useState<FilterState>(initial.current.filters)
  const [sort, setSortState] = useState<SortState>(initial.current.sort ?? DEFAULT_SORT)
  const [selectedId, setSelectedIdState] = useState<string | null>(initial.current.selectedId)
  const [nav, setNavState] = useState<NavigationState>(initial.current.nav)
  const [page, setPage] = useState(1)
  const pushHistoryRef = useRef(false)
  const lastSyncedRef = useRef({ filters, sort, selectedId, nav })

  // Explicit navigation pushes a history entry; drawer open/close and sort sync immediately
  // (so an immediate Back never races a pending timer); keyword typing debounce-replaces.
  useEffect(() => {
    const prev = lastSyncedRef.current
    const hash = filtersToHash(filters, sort, selectedId, nav)
    const url = `${window.location.pathname}${window.location.search}${hash}`
    const current = `${window.location.pathname}${window.location.search}${window.location.hash}`
    // Filter edits (e.g. keyword typing) debounce history.replaceState by 150ms to avoid
    // rapid replaceState calls (Safari SecurityError); drawer/sort/nav stay immediate.
    const immediate =
      pushHistoryRef.current ||
      prev.selectedId !== selectedId ||
      prev.nav !== nav ||
      prev.sort !== sort
    lastSyncedRef.current = { filters, sort, selectedId, nav }

    if (pushHistoryRef.current) {
      pushHistoryRef.current = false
      if (url !== current) window.history.pushState(null, "", url)
      return
    }
    if (url === current) return
    if (immediate) {
      window.history.replaceState(null, "", url)
      return
    }
    const timer = window.setTimeout(() => {
      if (url !== `${window.location.pathname}${window.location.search}${window.location.hash}`) {
        window.history.replaceState(null, "", url)
      }
    }, 150)
    return () => window.clearTimeout(timer)
  }, [filters, sort, selectedId, nav])

  useEffect(() => {
    const onPop = () => {
      const parsed = parseHash(window.location.hash)
      setFiltersState(parsed.filters)
      setSortState(parsed.sort ?? DEFAULT_SORT)
      setSelectedIdState(parsed.selectedId)
      setNavState(parsed.nav)
      setPage(1)
    }
    window.addEventListener("popstate", onPop)
    return () => window.removeEventListener("popstate", onPop)
  }, [])

  const setFilters = useCallback((next: FilterState | ((prev: FilterState) => FilterState)) => {
    setFiltersState(next)
    setPage(1)
  }, [])

  const patchFilters = useCallback((patch: Partial<FilterState>) => {
    setFiltersState((prev) => ({ ...prev, ...patch }))
    setPage(1)
  }, [])

  const resetFilters = useCallback(() => {
    setFiltersState(emptyFilters())
    setPage(1)
  }, [])

  const setSort = useCallback((next: SortState | ((prev: SortState) => SortState)) => {
    setSortState(next)
    setPage(1)
  }, [])

  const setSelectedId = useCallback((id: string | null) => {
    setSelectedIdState(id)
  }, [])

  const setNav = useCallback((next: NavigationState | ((prev: NavigationState) => NavigationState)) => {
    setNavState((prev) => {
      const resolved = typeof next === "function" ? next(prev) : next
      if (sameNavigation(prev, resolved)) return prev
      pushHistoryRef.current = true
      return resolved
    })
  }, [])

  const navigate = useCallback((patch: Partial<NavigationState>) => {
    setNavState((prev) => {
      const resolved = { ...prev, ...patch }
      if (sameNavigation(prev, resolved)) return prev
      pushHistoryRef.current = true
      return resolved
    })
  }, [])

  const resetNavigation = useCallback(() => {
    setNavState(DEFAULT_NAV)
  }, [])

  return {
    filters,
    setFilters,
    patchFilters,
    resetFilters,
    sort,
    setSort,
    selectedId,
    setSelectedId,
    nav,
    setNav,
    navigate,
    resetNavigation,
    page,
    setPage,
  }
}
