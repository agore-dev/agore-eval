import test from "node:test"
import assert from "node:assert/strict"
import fs from "node:fs"
import path from "node:path"
import { actionRoot, repoRoot } from "./helpers.ts"

test("action.yml declares a bundled Node 24 JavaScript action", () => {
  const manifest = fs.readFileSync(path.join(repoRoot, "action.yml"), "utf8")
  assert.match(manifest, /^name: agore-eval$/m)
  assert.match(manifest, /^runs:\n  using: node24\n  main: action\/dist\/index\.cjs$/m)
  assert.ok(!manifest.includes("using: composite"), "action must not be a composite action")
  assert.ok(fs.existsSync(path.join(actionRoot, "dist", "index.cjs")), "dist/index.cjs must be committed")
  assert.ok(fs.existsSync(path.join(actionRoot, "src", "main.ts")), "TypeScript entrypoint must exist")
})

test("action.yml exposes the documented inputs and outputs", () => {
  const manifest = fs.readFileSync(path.join(repoRoot, "action.yml"), "utf8")
  for (const name of [
    "version",
    "command",
    "evaluation",
    "out",
    "run",
    "format",
    "output",
    "policy",
    "quiet",
    "summary",
    "github-token",
    "args",
  ]) {
    assert.match(manifest, new RegExp(`^  ${name}:$`, "m"), `missing input ${name}`)
  }
  for (const name of ["version", "bin", "run-id", "run-dir"]) {
    assert.match(manifest, new RegExp(`^  ${name}:$`, "m"), `missing output ${name}`)
  }
})
