import type { ActionInputs } from "./inputs.ts"

export function buildCliArgs(bin: string, inputs: ActionInputs): string[] {
  const args: string[] = []
  switch (inputs.command) {
    case "eval":
      args.push(bin, "--no-color", "--out", inputs.out, "eval", inputs.evaluation)
      if (inputs.quiet) args.push("--quiet")
      break
    case "inspect":
      args.push(bin, "--no-color", "inspect", inputs.evaluation)
      if (inputs.format) args.push("--format", inputs.format)
      if (inputs.output) args.push("--output", inputs.output)
      break
    case "report":
      args.push(bin, "--no-color", "--out", inputs.out, "report", inputs.run)
      if (inputs.format) args.push("--format", inputs.format)
      if (inputs.output) args.push("--output", inputs.output)
      break
    case "ci-gate":
      args.push(
        bin,
        "--no-color",
        "ci",
        "gate",
        "--out",
        inputs.out,
        "--policy",
        inputs.policy,
      )
      if (inputs.format) args.push("--format", inputs.format)
      break
    case "ci-comment":
      args.push(bin, "--no-color", "ci", "comment", "--out", inputs.out)
      if (inputs.output) args.push("--output", inputs.output)
      break
    case "version":
      args.push(bin, "--no-color", "version")
      break
    case "none":
      return []
  }
  args.push(...inputs.args)
  return args
}

export function resolvesRun(command: ActionInputs["command"]): boolean {
  return command === "eval" || command === "report"
}

export function runReference(command: ActionInputs["command"], inputs: ActionInputs): string {
  return command === "eval" ? "latest" : inputs.run
}
