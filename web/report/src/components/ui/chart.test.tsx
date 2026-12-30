import { render } from "@testing-library/react"
import { describe, expect, it } from "vitest"
import { ChartStyle, type ChartConfig } from "@/components/ui/chart"

describe("ChartStyle CSS injection guard", () => {
  it("renders whitelisted ids, keys, and colors", () => {
    const config: ChartConfig = {
      pass_rate: { color: "var(--chart-1)" },
      score: { theme: { light: "#abc123", dark: "rgb(10, 20, 30)" } },
      plain: { color: "red" },
    }
    const { container } = render(<ChartStyle id="chart-safe_1" config={config} />)
    const html = container.querySelector("style")?.textContent ?? ""
    expect(html).toContain(`[data-chart="chart-safe_1"]`)
    expect(html).toContain("--color-pass_rate: var(--chart-1);")
    expect(html).toContain("--color-score: #abc123;")
    expect(html).toContain("--color-plain: red;")
  })

  it("rejects malicious id, key, and color payloads", () => {
    expect(render(<ChartStyle id={`x] { background: url(https://evil) } </style><script>alert(1)</script>`} config={{ a: { color: "red" } }} />).container.querySelector("style")).toBeNull()

    const hostileConfig: ChartConfig = {
      [`a: red; } </style><script>alert(1)</script>`]: { color: "red" },
      goodKey: { color: "red; } body { display: none }" },
      urlColor: { color: "url(https://evil.example/x)" },
      exprColor: { color: "expression(alert(1))" },
      valid: { color: "#ff00aa" },
    }
    const { container } = render(<ChartStyle id="chart-safe" config={hostileConfig} />)
    const html = container.querySelector("style")?.textContent ?? ""
    expect(html).not.toContain("script")
    expect(html).not.toContain("evil.example")
    expect(html).not.toContain("expression(")
    expect(html).not.toContain("display: none")
    expect(html).not.toContain("alert(1)")
    expect(html).not.toContain("goodKey")
    expect(html).not.toContain("urlColor")
    expect(html).not.toContain("exprColor")
    expect(html).toContain("--color-valid: #ff00aa;")
  })
})
