import test from "node:test"
import assert from "node:assert/strict"
import {
  inputEnvName,
  parseBooleanInput,
  parseCommand,
  resolveInputs,
  splitArgs,
} from "../src/inputs.ts"

test("inputEnvName matches GitHub runner variable names", () => {
  assert.equal(inputEnvName("github-token"), "INPUT_GITHUB-TOKEN")
  assert.equal(inputEnvName("out"), "INPUT_OUT")
})

test("resolveInputs applies defaults", () => {
  const inputs = resolveInputs({})
  assert.deepEqual(inputs, {
    version: "latest",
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
  })
})

test("resolveInputs trims values and parses options", () => {
  const inputs = resolveInputs({
    "INPUT_VERSION": "  v0.2.0  ",
    "INPUT_COMMAND": "CI-GATE",
    "INPUT_EVALUATION": " evals/main.yaml ",
    "INPUT_OUT": " eval-out ",
    "INPUT_RUN": " run_123 ",
    "INPUT_FORMAT": " sarif ",
    "INPUT_OUTPUT": " agore-eval.sarif ",
    "INPUT_POLICY": " .agore/custom.yaml ",
    "INPUT_QUIET": "false",
    "INPUT_SUMMARY": "0",
    "INPUT_GITHUB-TOKEN": " secret-token ",
    "INPUT_ARGS": "--strict --filter 'tag one'",
  })
  assert.equal(inputs.version, "v0.2.0")
  assert.equal(inputs.command, "ci-gate")
  assert.equal(inputs.evaluation, "evals/main.yaml")
  assert.equal(inputs.out, "eval-out")
  assert.equal(inputs.run, "run_123")
  assert.equal(inputs.format, "sarif")
  assert.equal(inputs.output, "agore-eval.sarif")
  assert.equal(inputs.policy, ".agore/custom.yaml")
  assert.equal(inputs.quiet, false)
  assert.equal(inputs.summary, false)
  assert.equal(inputs.githubToken, "secret-token")
  assert.deepEqual(inputs.args, ["--strict", "--filter", "tag one"])
})

test("parseCommand accepts aliases and rejects unknown commands", () => {
  assert.equal(parseCommand("eval"), "eval")
  assert.equal(parseCommand("inspect"), "inspect")
  assert.equal(parseCommand("report"), "report")
  assert.equal(parseCommand("ci gate"), "ci-gate")
  assert.equal(parseCommand("ci_gate"), "ci-gate")
  assert.equal(parseCommand("ci comment"), "ci-comment")
  assert.equal(parseCommand("ci_comment"), "ci-comment")
  assert.equal(parseCommand("version"), "version")
  assert.equal(parseCommand("install"), "none")
  assert.equal(parseCommand("none"), "none")
  assert.throws(() => parseCommand("bogus"), /unsupported command 'bogus'/)
})

test("parseBooleanInput accepts truthy and falsy spellings", () => {
  for (const value of ["1", "true", "TRUE", "yes", "on"]) {
    assert.equal(parseBooleanInput(value, "quiet"), true)
  }
  for (const value of ["0", "false", "False", "no", "off"]) {
    assert.equal(parseBooleanInput(value, "quiet"), false)
  }
  assert.throws(() => parseBooleanInput("maybe", "quiet"), /invalid quiet value/)
})

test("splitArgs handles whitespace, quotes, and escapes", () => {
  assert.deepEqual(splitArgs(""), [])
  assert.deepEqual(splitArgs("   "), [])
  assert.deepEqual(splitArgs("--trials 2  --filter smoke"), ["--trials", "2", "--filter", "smoke"])
  assert.deepEqual(splitArgs("--filter 'tag one' --note \"two words\" plain"), [
    "--filter",
    "tag one",
    "--note",
    "two words",
    "plain",
  ])
  assert.deepEqual(splitArgs("--note \"it's\" --path a\\ b"), ["--note", "it's", "--path", "a b"])
  assert.deepEqual(splitArgs("\"\""), [""])
  assert.throws(() => splitArgs("--filter 'unterminated"), /unterminated quote/)
})
