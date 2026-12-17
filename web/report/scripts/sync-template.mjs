#!/usr/bin/env node
/**
 * Stamps a deterministic SHA-256 of all SPA build inputs into the built HTML and
 * syncs it to internal/report/template.html (go:embed).
 *
 * internal/report TestEmbeddedTemplateMatchesWebSource recomputes the same hash in
 * pure Go, so `./dx check` fails on clean checkouts if web/report and the embedded
 * template ever drift — without requiring Node.
 */
import crypto from "node:crypto"
import fs from "node:fs"
import path from "node:path"
import { fileURLToPath } from "node:url"

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const webRoot = path.resolve(__dirname, "..")
const repoRoot = path.resolve(webRoot, "../..")

const ROOT_FILES = ["index.html", "package.json", "pnpm-lock.yaml", "tsconfig.json", "vite.config.ts"]
const SKIP_RE = /\.test\.(ts|tsx|mjs)$/

function collectFiles(dir, base = dir) {
  const out = []
  for (const entry of fs.readdirSync(dir, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name, "en"))) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) out.push(...collectFiles(full, base))
    else if (entry.isFile() && !SKIP_RE.test(entry.name)) out.push(path.relative(base, full).split(path.sep).join("/"))
  }
  return out
}

export function computeSourceHash(root = webRoot) {
  const relPaths = [
    ...ROOT_FILES.filter((f) => fs.existsSync(path.join(root, f))),
    ...collectFiles(path.join(root, "src"), root),
  ].sort()

  const h = crypto.createHash("sha256")
  for (const rel of relPaths) {
    const content = fs.readFileSync(path.join(root, rel))
    h.update(`web/report/${rel}\0`)
    h.update(content)
    h.update("\0")
  }
  return h.digest("hex")
}

export function syncTemplate() {
  const hash = computeSourceHash(webRoot)
  const distPath = path.join(webRoot, "dist", "index.html")
  let html = fs.readFileSync(distPath, "utf8")
  const meta = `<meta name="agore-report-source-hash" content="${hash}" />`
  if (/<meta\s+name="agore-report-source-hash"[^>]*>/.test(html)) {
    html = html.replace(/<meta\s+name="agore-report-source-hash"[^>]*>/, meta)
  } else {
    html = html.replace(/<meta\s+charset="UTF-8"\s*\/>/i, (m) => `${m}\n    ${meta}`)
  }
  fs.writeFileSync(distPath, html)
  const target = path.join(repoRoot, "internal", "report", "template.html")
  fs.writeFileSync(target, html)
  console.log(`synced ${path.relative(repoRoot, target)} (source hash ${hash.slice(0, 12)})`)
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  syncTemplate()
}
