import test from "node:test"
import assert from "node:assert/strict"
import fs from "node:fs"
import os from "node:os"
import path from "node:path"
import type { ActionInputs } from "../src/inputs.ts"
import { runCommand } from "../src/run.ts"
import { parseKeyValues, readLines, writeFakeBinary } from "./helpers.ts"

function inputs(overrides: Partial<ActionInputs> = {}): ActionInputs {
  return {
    version: "v9.9.9",
    command: "eval",
    evaluation: "eval.yaml",
    out: "runs-fake",
    run: "latest",
    format: "",
    output: "",
    policy: ".agore/gate.yaml",
    quiet: true,
    summary: true,
    githubToken: "",
    args: [],
    ...overrides,
  }
}

test("runCommand executes eval, resolves outputs, and appends the step summary", async (t) => {
  if (process.platform === "win32") {
    t.skip("runner tests use bash")
    return
  }
  const work = fs.mkdtempSync(path.join(os.tmpdir(), "agore-eval-run-"))
  try {
    const fakeBin = writeFakeBinary(work)
    const logFile = path.join(work, "invocations.log")
    const tokenLog = path.join(work, "token.log")
    const summaryFile = path.join(work, "github-summary")
    const logs: string[] = []
    const result = await runCommand(
      fakeBin,
      inputs({ args: ["--trials", "2", "--filter", "smoke"], githubToken: "test-token" }),
      {
        env: {
          ...process.env,
          GITHUB_STEP_SUMMARY: summaryFile,
          FAKE_LOG: logFile,
          FAKE_TOKEN_LOG: tokenLog,
          FAKE_ROOT: work,
        },
        cwd: work,
        log: (message) => logs.push(message),
      },
    )
    assert.equal(result.status, 0)
    assert.equal(result.runId, "run_test")
    assert.equal(result.runDir, path.join(work, "runs-fake", "run_test"))
    assert.deepEqual(readLines(logFile), [
      "--no-color --out runs-fake eval eval.yaml --quiet --trials 2 --filter smoke",
      "--no-color --out runs-fake report latest --format json",
      "--no-color --out runs-fake report run_test --format md",
    ])
    assert.deepEqual(readLines(tokenLog), ["test-token", "test-token", "test-token"])
    assert.match(fs.readFileSync(summaryFile, "utf8"), /# Fake report/)
    assert.match(logs.join("\n"), /appended report summary for run_test/)
  } finally {
    fs.rmSync(work, { recursive: true, force: true })
  }
})

test("runCommand omits --quiet when disabled and returns failure status", async (t) => {
  if (process.platform === "win32") {
    t.skip("runner tests use bash")
    return
  }
  const work = fs.mkdtempSync(path.join(os.tmpdir(), "agore-eval-run-fail-"))
  try {
    const fakeBin = writeFakeBinary(work)
    const logFile = path.join(work, "invocations.log")
    const result = await runCommand(fakeBin, inputs({ quiet: false }), {
      env: {
        ...process.env,
        FAKE_LOG: logFile,
        FAKE_ROOT: work,
        FAKE_FAIL_CODE: "7",
      },
      cwd: work,
    })
    assert.equal(result.status, 7)
    assert.equal(result.runId, "")
    assert.equal(result.runDir, "")
    const invocations = readLines(logFile)
    assert.equal(invocations.length, 1)
    assert.equal(invocations[0], "--no-color --out runs-fake eval eval.yaml")
  } finally {
    fs.rmSync(work, { recursive: true, force: true })
  }
})

test("runCommand handles install-only none without invoking the binary", async (t) => {
  if (process.platform === "win32") {
    t.skip("runner tests use bash")
    return
  }
  const work = fs.mkdtempSync(path.join(os.tmpdir(), "agore-eval-run-none-"))
  try {
    const fakeBin = writeFakeBinary(work)
    const logFile = path.join(work, "invocations.log")
    const result = await runCommand(fakeBin, inputs({ command: "none", args: ["--ignored"] }), {
      env: { ...process.env, FAKE_LOG: logFile, FAKE_ROOT: work },
      cwd: work,
    })
    assert.deepEqual(result, { status: 0, runId: "", runDir: "" })
    assert.deepEqual(readLines(logFile), [])
  } finally {
    fs.rmSync(work, { recursive: true, force: true })
  }
})

test("runCommand passes githubToken through GITHUB_TOKEN", async (t) => {
  if (process.platform === "win32") {
    t.skip("runner tests use bash")
    return
  }
  const work = fs.mkdtempSync(path.join(os.tmpdir(), "agore-eval-run-token-"))
  try {
    const fakeBin = writeFakeBinary(work)
    const tokenLog = path.join(work, "token.log")
    const result = await runCommand(fakeBin, inputs({ command: "version", githubToken: "secret" }), {
      env: { ...process.env, FAKE_TOKEN_LOG: tokenLog, FAKE_ROOT: work },
      cwd: work,
    })
    assert.equal(result.status, 0)
    assert.deepEqual(readLines(tokenLog), ["secret"])
  } finally {
    fs.rmSync(work, { recursive: true, force: true })
  }
})

test("parseKeyValues parses GitHub output files", () => {
  const work = fs.mkdtempSync(path.join(os.tmpdir(), "agore-eval-output-"))
  try {
    const file = path.join(work, "out")
    fs.writeFileSync(file, "version=v0.1.0\nrun-id=run_1\nempty=\n")
    assert.deepEqual(parseKeyValues(file), {
      version: "v0.1.0",
      "run-id": "run_1",
      empty: "",
    })
  } finally {
    fs.rmSync(work, { recursive: true, force: true })
  }
})
