import * as core from "@actions/core"
import { resolveInputs } from "./inputs.ts"
import { installBinary } from "./install.ts"
import { runCommand } from "./run.ts"

async function main(): Promise<void> {
  const inputs = resolveInputs(process.env)
  if (inputs.githubToken) {
    core.setSecret(inputs.githubToken)
  }
  const log = (message: string) => core.info(message)

  const installed = await installBinary({
    version: inputs.version,
    env: process.env,
    log,
  })
  core.setOutput("version", installed.version)
  core.setOutput("bin", installed.bin)

  const result = await runCommand(installed.bin, inputs, { env: process.env, log })
  core.setOutput("run-id", result.runId)
  core.setOutput("run-dir", result.runDir)

  if (result.status !== 0) {
    core.error(`agore-eval exited with code ${result.status}`)
    process.exitCode = result.status
  }
}

main().catch((error: unknown) => {
  const message = error instanceof Error ? error.message : String(error)
  core.setFailed(message)
})
