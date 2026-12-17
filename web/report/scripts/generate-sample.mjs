#!/usr/bin/env node
/**
 * Generates public/sample-report.json from a REAL agore-eval run of
 * fixtures/coding-eval (mock models, real sessions, tool calls, diffs, costs).
 * Invoked via `./dx report-web-sample` from the repository root.
 */
import { execFileSync } from "node:child_process"
import fs from "node:fs"
import os from "node:os"
import path from "node:path"
import { fileURLToPath } from "node:url"

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const webRoot = path.resolve(__dirname, "..")
const repoRoot = path.resolve(webRoot, "../..")
const binary = path.join(repoRoot, "bin", "agore-eval")
const fixture = path.join(webRoot, "fixtures", "coding-eval", "eval.yaml")

if (!fs.existsSync(binary)) {
  execFileSync(path.join(repoRoot, "dx"), ["build"], { stdio: "inherit" })
}

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "agore-report-sample-"))
try {
  execFileSync(binary, ["eval", "--out", path.join(tmp, "runs"), "--quiet", fixture], {
    stdio: ["ignore", "inherit", "inherit"],
  })
  const runsDir = path.join(tmp, "runs")
  const runDirs = fs.readdirSync(runsDir).filter((d) => d.startsWith("run_")).sort()
  if (runDirs.length === 0) throw new Error("no run directory produced")
  const html = fs.readFileSync(path.join(runsDir, runDirs[runDirs.length - 1], "report.html"), "utf8")
  const match = html.match(/<script[^>]*\bid="report-data"[^>]*>([\s\S]*?)<\/script>/)
  if (!match) throw new Error("report-data script not found in generated report.html")
  const json = match[1].replace(/<\\\//g, "</")
  const parsed = JSON.parse(json)
  const outDir = path.join(webRoot, "public")
  fs.mkdirSync(outDir, { recursive: true })
  const outPath = path.join(outDir, "sample-report.json")
  fs.writeFileSync(outPath, `${JSON.stringify(parsed, null, 2)}\n`)
  console.log(`wrote ${path.relative(repoRoot, outPath)} (${parsed.results.length} real results, run ${parsed.run.id})`)
} finally {
  fs.rmSync(tmp, { recursive: true, force: true })
}
