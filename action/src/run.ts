import fs from "node:fs"
import path from "node:path"
import { spawn } from "node:child_process"
import type { ActionInputs } from "./inputs.ts"
import { buildCliArgs, resolvesRun, runReference } from "./command.ts"

export interface RunResult {
  status: number
  runId: string
  runDir: string
}

function spawnInherit(argv: string[], env: NodeJS.ProcessEnv, cwd: string): Promise<number> {
  return new Promise((resolve, reject) => {
    const child = spawn(argv[0], argv.slice(1), { stdio: "inherit", env, cwd })
    child.on("error", reject)
    child.on("close", (code) => resolve(code ?? 1))
  })
}

function captureStdout(argv: string[], env: NodeJS.ProcessEnv, cwd: string): Promise<string | null> {
  return new Promise((resolve) => {
    const child = spawn(argv[0], argv.slice(1), {
      stdio: ["ignore", "pipe", "ignore"],
      env,
      cwd,
    })
    const chunks: Buffer[] = []
    child.stdout.on("data", (chunk: Buffer) => chunks.push(chunk))
    child.on("error", () => resolve(null))
    child.on("close", (code) => {
      if (code !== 0) {
        resolve(null)
        return
      }
      resolve(Buffer.concat(chunks).toString("utf8"))
    })
  })
}

export async function runCommand(
  bin: string,
  inputs: ActionInputs,
  options: { env?: NodeJS.ProcessEnv; log?: (message: string) => void; cwd?: string } = {},
): Promise<RunResult> {
  const env: NodeJS.ProcessEnv = { ...(options.env ?? process.env) }
  const log = options.log ?? (() => {})
  const cwd = options.cwd ?? process.cwd()
  if (inputs.githubToken) {
    env.GITHUB_TOKEN = inputs.githubToken
  }

  const argv = buildCliArgs(bin, inputs)
  if (argv.length === 0) {
    return { status: 0, runId: "", runDir: "" }
  }

  log(`running: ${argv.join(" ")}`)
  const status = await spawnInherit(argv, env, cwd)

  let runId = ""
  let runDir = ""
  if (status === 0 && resolvesRun(inputs.command)) {
    const ref = runReference(inputs.command, inputs)
    const json = await captureStdout(
      [bin, "--no-color", "--out", inputs.out, "report", ref, "--format", "json"],
      env,
      cwd,
    )
    if (json !== null) {
      try {
        const summary = JSON.parse(json) as { run?: { id?: unknown } }
        if (typeof summary.run?.id === "string") runId = summary.run.id
      } catch {
        runId = ""
      }
    }
    if (runId) {
      runDir = path.resolve(cwd, inputs.out, runId)
    }

    const summaryFile = (env.GITHUB_STEP_SUMMARY ?? "").trim()
    if (inputs.summary && runId && summaryFile) {
      const markdown = await captureStdout(
        [bin, "--no-color", "--out", inputs.out, "report", runId, "--format", "md"],
        env,
        cwd,
      )
      if (markdown !== null) {
        fs.mkdirSync(path.dirname(summaryFile), { recursive: true })
        fs.appendFileSync(summaryFile, markdown)
        log(`appended report summary for ${runId} to GITHUB_STEP_SUMMARY`)
      }
    }
  }

  return { status, runId, runDir }
}
