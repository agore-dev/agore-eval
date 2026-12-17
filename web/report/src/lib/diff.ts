export type DiffLineType = "context" | "add" | "remove" | "collapse"

export interface DiffLine {
  type: DiffLineType
  oldLine?: number
  newLine?: number
  text: string
  /** Number of hidden context lines when type === "collapse". */
  hiddenCount?: number
}

export interface FileDiff {
  lines: DiffLine[]
  added: number
  removed: number
  isBinaryOrEmpty: boolean
}

function splitLines(text: string): string[] {
  if (text === "") return []
  const normalized = text.replace(/\r\n/g, "\n")
  const lines = normalized.split("\n")
  if (lines[lines.length - 1] === "") lines.pop()
  return lines
}

/**
 * Line-level LCS diff with 3 lines of surrounding context and collapsible unchanged runs.
 * Falls back to a trimmed common prefix/suffix replacement when inputs are very large.
 */
export function diffLines(before = "", after = "", context = 3): FileDiff {
  const a = splitLines(before)
  const b = splitLines(after)

  if (a.length === 0 && b.length === 0) {
    return { lines: [], added: 0, removed: 0, isBinaryOrEmpty: true }
  }

  let raw: DiffLine[]
  if (a.length * b.length > 250_000) {
    raw = fallbackDiff(a, b)
  } else {
    raw = lcsDiff(a, b)
  }

  const added = raw.filter((l) => l.type === "add").length
  const removed = raw.filter((l) => l.type === "remove").length

  if (context < 0) {
    return { lines: raw, added, removed, isBinaryOrEmpty: false }
  }

  const keep = new Array<boolean>(raw.length).fill(false)
  for (let i = 0; i < raw.length; i++) {
    if (raw[i].type !== "context") {
      const start = Math.max(0, i - context)
      const end = Math.min(raw.length - 1, i + context)
      for (let j = start; j <= end; j++) keep[j] = true
    }
  }

  const lines: DiffLine[] = []
  let hidden = 0
  for (let i = 0; i < raw.length; i++) {
    if (!keep[i] && raw[i].type === "context") {
      hidden++
      continue
    }
    if (hidden > 0) {
      lines.push({ type: "collapse", text: `${hidden} unchanged lines`, hiddenCount: hidden })
      hidden = 0
    }
    lines.push(raw[i])
  }
  if (hidden > 0) {
    lines.push({ type: "collapse", text: `${hidden} unchanged lines`, hiddenCount: hidden })
  }

  return { lines, added, removed, isBinaryOrEmpty: false }
}

function lcsDiff(a: string[], b: string[]): DiffLine[] {
  const n = a.length
  const m = b.length
  const dp: Uint32Array[] = Array.from({ length: n + 1 }, () => new Uint32Array(m + 1))
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      dp[i][j] = a[i] === b[j] ? dp[i + 1][j + 1] + 1 : Math.max(dp[i + 1][j], dp[i][j + 1])
    }
  }

  const out: DiffLine[] = []
  let i = 0
  let j = 0
  while (i < n && j < m) {
    if (a[i] === b[j]) {
      out.push({ type: "context", oldLine: i + 1, newLine: j + 1, text: a[i] })
      i++
      j++
    } else if (dp[i + 1][j] >= dp[i][j + 1]) {
      out.push({ type: "remove", oldLine: i + 1, text: a[i] })
      i++
    } else {
      out.push({ type: "add", newLine: j + 1, text: b[j] })
      j++
    }
  }
  while (i < n) {
    out.push({ type: "remove", oldLine: i + 1, text: a[i] })
    i++
  }
  while (j < m) {
    out.push({ type: "add", newLine: j + 1, text: b[j] })
    j++
  }
  return out
}

function fallbackDiff(a: string[], b: string[]): DiffLine[] {
  let prefix = 0
  while (prefix < a.length && prefix < b.length && a[prefix] === b[prefix]) prefix++
  let suffix = 0
  while (
    suffix < a.length - prefix &&
    suffix < b.length - prefix &&
    a[a.length - 1 - suffix] === b[b.length - 1 - suffix]
  ) {
    suffix++
  }
  const out: DiffLine[] = []
  for (let i = 0; i < prefix; i++) out.push({ type: "context", oldLine: i + 1, newLine: i + 1, text: a[i] })
  for (let i = prefix; i < a.length - suffix; i++) out.push({ type: "remove", oldLine: i + 1, text: a[i] })
  for (let j = prefix; j < b.length - suffix; j++) out.push({ type: "add", newLine: j + 1, text: b[j] })
  for (let k = 0; k < suffix; k++) {
    out.push({
      type: "context",
      oldLine: a.length - suffix + k + 1,
      newLine: b.length - suffix + k + 1,
      text: a[a.length - suffix + k],
    })
  }
  return out
}
