import { describe, expect, it } from "vitest"
import { diffLines } from "@/lib/diff"

describe("diffLines", () => {
  it("computes line additions, removals, and line numbers", () => {
    const before = '{\n  "port": 8080,\n  "debug": true\n}\n'
    const after = '{\n  "port": 9090,\n  "debug": false\n}\n'
    const d = diffLines(before, after)
    expect(d.added).toBe(2)
    expect(d.removed).toBe(2)
    expect(d.lines.map((l) => l.type)).toEqual([
      "context",
      "remove",
      "remove",
      "add",
      "add",
      "context",
    ])
    expect(d.lines[1]).toMatchObject({ type: "remove", oldLine: 2, text: '  "port": 8080,' })
    expect(d.lines[3]).toMatchObject({ type: "add", newLine: 2, text: '  "port": 9090,' })
  })

  it("handles newly created files from empty snapshots", () => {
    const d = diffLines("", "hello\nworld\n")
    expect(d.added).toBe(2)
    expect(d.removed).toBe(0)
    expect(d.lines.every((l) => l.type === "add")).toBe(true)
  })

  it("collapses long unchanged runs while keeping 3 context lines", () => {
    const before = Array.from({ length: 20 }, (_, i) => `line ${i + 1}`).join("\n")
    const after = before.replace("line 10", "line TEN")
    const d = diffLines(before, after, 3)
    const collapses = d.lines.filter((l) => l.type === "collapse")
    expect(collapses).toHaveLength(2)
    expect(collapses[0].hiddenCount).toBe(6) // lines 1..6
    expect(collapses[1].hiddenCount).toBe(7) // lines 14..20
  })

  it("handles identical and empty inputs", () => {
    expect(diffLines("", "").isBinaryOrEmpty).toBe(true)
    const same = diffLines("a\nb", "a\nb")
    expect(same.added).toBe(0)
    expect(same.removed).toBe(0)
  })
})
