import test from "node:test"
import assert from "node:assert/strict"
import crypto from "node:crypto"
import fs from "node:fs"
import os from "node:os"
import path from "node:path"
import { spawn } from "node:child_process"
import { actionRoot, FAKE_BINARY_SCRIPT, makeTarGz, parseKeyValues, readLines, startReleaseServer } from "./helpers.ts"
import { detectPlatformTarget, releaseAssetName } from "../src/install.ts"

interface SpawnResult {
  code: number | null
  stdout: string
  stderr: string
}

function spawnAction(args: {
  cwd: string
  env: NodeJS.ProcessEnv
}): Promise<SpawnResult> {
  return new Promise((resolve, reject) => {
    const entry = path.join(actionRoot, "dist", "index.cjs")
    const child = spawn(process.execPath, [entry], {
      cwd: args.cwd,
      env: args.env,
      stdio: ["ignore", "pipe", "pipe"],
    })
    let stdout = ""
    let stderr = ""
    child.stdout.on("data", (chunk: Buffer) => {
      stdout += chunk.toString("utf8")
    })
    child.stderr.on("data", (chunk: Buffer) => {
      stderr += chunk.toString("utf8")
    })
    child.on("error", reject)
    child.on("close", (code) => resolve({ code, stdout, stderr }))
  })
}

function cleanEnv(overrides: NodeJS.ProcessEnv): NodeJS.ProcessEnv {
  const env: NodeJS.ProcessEnv = { ...process.env }
  for (const key of Object.keys(env)) {
    if (key.startsWith("INPUT_") || key === "GITHUB_TOKEN" || key === "GITHUB_STEP_SUMMARY") {
      delete env[key]
    }
  }
  return { ...env, ...overrides }
}

test("bundled action installs a verified release and runs eval end to end", async (t) => {
  if (process.platform !== "linux" && process.platform !== "darwin") {
    t.skip("installer supports Linux and macOS")
    return
  }
  const target = detectPlatformTarget()
  const version = "v9.9.9"
  const asset = releaseAssetName(version, target)
  const archive = makeTarGz(FAKE_BINARY_SCRIPT)
  const digest = crypto.createHash("sha256").update(archive).digest("hex")
  const server = await startReleaseServer({
    [`/${version}/checksums.txt`]: { body: `${digest}  ${asset}\n` },
    [`/${version}/${asset}`]: { body: archive },
  })
  const work = fs.mkdtempSync(path.join(os.tmpdir(), "agore-eval-action-e2e-"))
  try {
    const logFile = path.join(work, "invocations.log")
    const tokenLog = path.join(work, "token.log")
    const outFile = path.join(work, "github-output")
    const pathFile = path.join(work, "github-path")
    const summaryFile = path.join(work, "github-summary")
    fs.writeFileSync(outFile, "")
    fs.writeFileSync(pathFile, "")
    fs.writeFileSync(summaryFile, "")
    const result = await spawnAction({
      cwd: work,
      env: cleanEnv({
        INPUT_VERSION: version,
        INPUT_COMMAND: "eval",
        INPUT_EVALUATION: "eval.yaml",
        INPUT_OUT: "runs-fake",
        INPUT_QUIET: "true",
        INPUT_SUMMARY: "true",
        INPUT_ARGS: "--trials 2 --filter 'tag one'",
        "INPUT_GITHUB-TOKEN": "test-token",
        RUNNER_TEMP: path.join(work, "tool"),
        GITHUB_OUTPUT: outFile,
        GITHUB_PATH: pathFile,
        GITHUB_STEP_SUMMARY: summaryFile,
        AGORE_EVAL_RELEASE_BASE_URL: server.url,
        FAKE_LOG: logFile,
        FAKE_TOKEN_LOG: tokenLog,
        FAKE_ROOT: work,
      }),
    })
    assert.equal(result.code, 0, `stdout:\n${result.stdout}\nstderr:\n${result.stderr}`)
    const outputs = parseKeyValues(outFile)
    assert.equal(outputs.version, version)
    assert.ok(outputs.bin && fs.existsSync(outputs.bin))
    assert.equal(outputs["run-id"], "run_test")
    assert.equal(outputs["run-dir"], path.join(work, "runs-fake", "run_test"))
    assert.equal(fs.readFileSync(pathFile, "utf8"), `${path.dirname(outputs.bin)}\n`)
    assert.match(fs.readFileSync(summaryFile, "utf8"), /# Fake report/)
    assert.deepEqual(readLines(logFile), [
      "version",
      "--no-color --out runs-fake eval eval.yaml --quiet --trials 2 --filter tag one",
      "--no-color --out runs-fake report latest --format json",
      "--no-color --out runs-fake report run_test --format md",
    ])
    const tokens = readLines(tokenLog)
    assert.equal(tokens[tokens.length - 1], "test-token")
  } finally {
    await server.close()
    fs.rmSync(work, { recursive: true, force: true })
  }
})

test("bundled action rejects unknown commands before installing", async () => {
  const work = fs.mkdtempSync(path.join(os.tmpdir(), "agore-eval-action-bad-"))
  try {
    const result = await spawnAction({
      cwd: work,
      env: cleanEnv({ INPUT_COMMAND: "bogus" }),
    })
    assert.equal(result.code, 1)
    assert.match(result.stdout + result.stderr, /unsupported command 'bogus'/)
  } finally {
    fs.rmSync(work, { recursive: true, force: true })
  }
})
