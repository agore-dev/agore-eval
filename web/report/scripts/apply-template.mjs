#!/usr/bin/env node
/**
 * Injects an existing report's data into the built single-file SPA bundle.
 *
 * Usage:
 *   node scripts/apply-template.mjs <input-report.html> [-o output.html]
 *   node scripts/apply-template.mjs --template dist/index.html --data payload.json -o report.html
 *
 * Preserves the exact <script id="report-data"> JSON contract and Go's "</" -> "<\/" escaping.
 */
import fs from "node:fs"
import path from "node:path"
import { fileURLToPath } from "node:url"

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const defaultTemplate = path.resolve(__dirname, "../dist/index.html")

function extractDataScript(html) {
  const match = html.match(/<script[^>]*\bid=["']report-data["'][^>]*>([\s\S]*?)<\/script>/i)
  if (!match) throw new Error('input HTML has no <script id="report-data"> payload')
  return match[1].trim()
}

function inject(templateHtml, rawJson) {
  const parsed = JSON.parse(rawJson.replace(/<\\\//g, "</"))
  const safe = JSON.stringify(parsed).replace(/<\//g, "<\\/")
  const tag = `<script id="report-data" type="application/json">${safe}</script>`
  if (/<script[^>]*\bid=["']report-data["'][^>]*>[\s\S]*?<\/script>/i.test(templateHtml)) {
    return templateHtml.replace(/<script[^>]*\bid=["']report-data["'][^>]*>[\s\S]*?<\/script>/i, () => tag)
  }
  return templateHtml.replace("</body>", `${tag}\n</body>`)
}

const args = process.argv.slice(2)
let input = ""
let output = ""
let template = defaultTemplate
let dataFile = ""
for (let i = 0; i < args.length; i++) {
  if (args[i] === "-o" || args[i] === "--output") output = args[++i]
  else if (args[i] === "--template") template = path.resolve(args[++i])
  else if (args[i] === "--data") dataFile = path.resolve(args[++i])
  else if (!input) input = path.resolve(args[i])
}

if (!input && !dataFile) {
  console.error("usage: node scripts/apply-template.mjs <report.html> [-o out.html] [--template dist/index.html]")
  process.exit(2)
}

const templateHtml = fs.readFileSync(template, "utf8")
const rawJson = dataFile ? fs.readFileSync(dataFile, "utf8") : extractDataScript(fs.readFileSync(input, "utf8"))
const result = inject(templateHtml, rawJson)
const target = output || (input ? input.replace(/\.html?$/i, ".spa.html") : path.resolve("report.html"))
fs.writeFileSync(target, result)
console.log(`wrote ${target} (${(Buffer.byteLength(result) / 1024).toFixed(1)} KiB, self-contained)`)
