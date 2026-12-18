import test from "node:test"
import assert from "node:assert/strict"
import { buildCliArgs, resolvesRun, runReference } from "../src/command.ts"
import type { ActionInputs } from "../src/inputs.ts"

function inputs(overrides: Partial<ActionInputs> = {}): ActionInputs {
  return {
    version: "v0.1.0",
    command: "eval",
    evaluation: "eval.yaml",
    out: "runs",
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

const bin = "/tools/agore-eval"

test("buildCliArgs builds eval commands and appends extra args", () => {
  assert.deepEqual(buildCliArgs(bin, inputs({ args: ["--trials", "2", "--filter", "smoke"] })), [
    bin,
    "--no-color",
    "--out",
    "runs",
    "eval",
    "eval.yaml",
    "--quiet",
    "--trials",
    "2",
    "--filter",
    "smoke",
  ])
  assert.deepEqual(buildCliArgs(bin, inputs({ quiet: false })), [
    bin,
    "--no-color",
    "--out",
    "runs",
    "eval",
    "eval.yaml",
  ])
})

test("buildCliArgs builds inspect commands", () => {
  assert.deepEqual(
    buildCliArgs(
      bin,
      inputs({
        command: "inspect",
        evaluation: "custom.yaml",
        format: "sarif",
        output: "out.sarif",
        args: ["--strict", "--offline"],
      }),
    ),
    [
      bin,
      "--no-color",
      "inspect",
      "custom.yaml",
      "--format",
      "sarif",
      "--output",
      "out.sarif",
      "--strict",
      "--offline",
    ],
  )
  assert.deepEqual(buildCliArgs(bin, inputs({ command: "inspect", evaluation: "eval.yaml" })), [
    bin,
    "--no-color",
    "inspect",
    "eval.yaml",
  ])
})

test("buildCliArgs builds report commands", () => {
  assert.deepEqual(
    buildCliArgs(
      bin,
      inputs({
        command: "report",
        out: "eval-out",
        run: "run_123",
        format: "junit",
        output: "report.xml",
      }),
    ),
    [
      bin,
      "--no-color",
      "--out",
      "eval-out",
      "report",
      "run_123",
      "--format",
      "junit",
      "--output",
      "report.xml",
    ],
  )
  assert.deepEqual(buildCliArgs(bin, inputs({ command: "report" })), [
    bin,
    "--no-color",
    "--out",
    "runs",
    "report",
    "latest",
  ])
})

test("buildCliArgs builds ci gate and comment commands", () => {
  assert.deepEqual(
    buildCliArgs(
      bin,
      inputs({
        command: "ci-gate",
        out: "eval-out",
        policy: ".agore/custom.yaml",
        format: "json",
        args: ["--check-name", "smoke"],
      }),
    ),
    [
      bin,
      "--no-color",
      "ci",
      "gate",
      "--out",
      "eval-out",
      "--policy",
      ".agore/custom.yaml",
      "--format",
      "json",
      "--check-name",
      "smoke",
    ],
  )
  assert.deepEqual(
    buildCliArgs(
      bin,
      inputs({ command: "ci-comment", out: "eval-out", output: "comment.md" }),
    ),
    [bin, "--no-color", "ci", "comment", "--out", "eval-out", "--output", "comment.md"],
  )
})

test("buildCliArgs builds version and install-only commands", () => {
  assert.deepEqual(buildCliArgs(bin, inputs({ command: "version" })), [bin, "--no-color", "version"])
  assert.deepEqual(buildCliArgs(bin, inputs({ command: "none", args: ["--ignored"] })), [])
})

test("run resolution helpers target eval and report only", () => {
  assert.equal(resolvesRun("eval"), true)
  assert.equal(resolvesRun("report"), true)
  for (const command of ["inspect", "ci-gate", "ci-comment", "version", "none"] as const) {
    assert.equal(resolvesRun(command), false)
  }
  assert.equal(runReference("eval", inputs({ run: "run_123" })), "latest")
  assert.equal(runReference("report", inputs({ run: "run_123" })), "run_123")
})
