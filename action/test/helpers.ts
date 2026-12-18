import fs from "node:fs"
import os from "node:os"
import path from "node:path"
import http from "node:http"
import { execFileSync } from "node:child_process"
import { fileURLToPath } from "node:url"

export const actionRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..")
export const repoRoot = path.resolve(actionRoot, "..")

export const FAKE_BINARY_SCRIPT = `#!/usr/bin/env bash
set -euo pipefail
if [ -n "\${FAKE_LOG:-}" ]; then printf '%s\\n' "$*" >> "$FAKE_LOG"; fi
if [ -n "\${FAKE_TOKEN_LOG:-}" ]; then printf '%s\\n' "\${GITHUB_TOKEN:-}" >> "$FAKE_TOKEN_LOG"; fi
args=" $* "
case "$args" in
  *" version "*)
    echo "fake agore-eval 9.9.9"
    ;;
  *" eval "*)
    mkdir -p "$FAKE_ROOT/runs-fake/run_test"
    printf '<html></html>\\n' > "$FAKE_ROOT/runs-fake/run_test/report.html"
    if [ -n "\${FAKE_FAIL_CODE:-}" ]; then exit "$FAKE_FAIL_CODE"; fi
    echo "fake eval complete"
    ;;
  *" report "*" --format json "*)
    printf '{\\n  "run": {\\n    "id": "run_test"\\n  }\\n}\\n'
    ;;
  *" report "*" --format md "*)
    printf '# Fake report\\n'
    ;;
esac
`

export function writeFakeBinary(dir: string): string {
  const bin = path.join(dir, "fake-agore-eval")
  fs.writeFileSync(bin, FAKE_BINARY_SCRIPT, { mode: 0o755 })
  return bin
}

export function makeTarGz(binaryContent: string): Buffer {
  const work = fs.mkdtempSync(path.join(os.tmpdir(), "agore-eval-tar-"))
  try {
    const src = path.join(work, "src")
    fs.mkdirSync(src, { recursive: true })
    const binary = path.join(src, "agore-eval")
    fs.writeFileSync(binary, binaryContent, { mode: 0o755 })
    const archive = path.join(work, "agore-eval.tar.gz")
    execFileSync("tar", ["-czf", archive, "-C", src, "agore-eval"])
    return fs.readFileSync(archive)
  } finally {
    fs.rmSync(work, { recursive: true, force: true })
  }
}

export interface ReleaseServer {
  url: string
  requests: string[]
  close(): Promise<void>
}

export async function startReleaseServer(
  routes: Record<string, { body: Buffer | string; status?: number }>,
): Promise<ReleaseServer> {
  const requests: string[] = []
  const server = http.createServer((req, res) => {
    const url = req.url ?? ""
    requests.push(url)
    const route = routes[url]
    if (!route) {
      res.writeHead(404)
      res.end("not found")
      return
    }
    res.writeHead(route.status ?? 200)
    res.end(route.body)
  })
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve))
  const address = server.address()
  if (!address || typeof address === "string") {
    server.close()
    throw new Error("failed to bind test HTTP server")
  }
  return {
    url: `http://127.0.0.1:${address.port}`,
    requests,
    close: () => new Promise<void>((resolve, reject) => server.close((err) => (err ? reject(err) : resolve()))),
  }
}

export function parseKeyValues(file: string): Record<string, string> {
  const out: Record<string, string> = {}
  if (!fs.existsSync(file)) return out
  const content = fs.readFileSync(file, "utf8").trim()
  if (!content) return out
  const lines = content.split(/\r?\n/)
  for (let i = 0; i < lines.length; i += 1) {
    const line = lines[i]
    const heredoc = line.match(/^([^=]+?)<<(.+)$/)
    if (heredoc) {
      const [, key, delimiter] = heredoc
      const values: string[] = []
      i += 1
      while (i < lines.length && lines[i] !== delimiter) {
        values.push(lines[i])
        i += 1
      }
      out[key] = values.join("\n")
      continue
    }
    const index = line.indexOf("=")
    if (index < 0) throw new Error(`malformed key-value line: ${line}`)
    out[line.slice(0, index)] = line.slice(index + 1)
  }
  return out
}

export function readLines(file: string): string[] {
  if (!fs.existsSync(file)) return []
  const content = fs.readFileSync(file, "utf8").trim()
  return content ? content.split(/\r?\n/) : []
}
