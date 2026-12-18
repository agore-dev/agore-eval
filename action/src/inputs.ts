export type ActionCommand =
  | "eval"
  | "inspect"
  | "report"
  | "ci-gate"
  | "ci-comment"
  | "version"
  | "none"

export interface ActionInputs {
  version: string
  command: ActionCommand
  evaluation: string
  out: string
  run: string
  format: string
  output: string
  policy: string
  quiet: boolean
  summary: boolean
  githubToken: string
  args: string[]
}

const COMMAND_ALIASES: Record<string, ActionCommand> = {
  eval: "eval",
  inspect: "inspect",
  report: "report",
  "ci-gate": "ci-gate",
  ci_gate: "ci-gate",
  "ci gate": "ci-gate",
  "ci-comment": "ci-comment",
  ci_comment: "ci-comment",
  "ci comment": "ci-comment",
  version: "version",
  none: "none",
  install: "none",
}

const TRUE_VALUES = new Set(["1", "true", "yes", "on"])
const FALSE_VALUES = new Set(["0", "false", "no", "off"])

export function inputEnvName(name: string): string {
  return `INPUT_${name.replace(/ /g, "_").toUpperCase()}`
}

export function readInput(env: NodeJS.ProcessEnv, name: string, defaultValue = ""): string {
  const raw = env[inputEnvName(name)]
  return (raw ?? defaultValue).trim()
}

export function parseBooleanInput(value: string, name: string): boolean {
  const normalized = value.trim().toLowerCase()
  if (TRUE_VALUES.has(normalized)) return true
  if (FALSE_VALUES.has(normalized)) return false
  throw new Error(`invalid ${name} value '${value}': use true or false`)
}

export function parseCommand(value: string): ActionCommand {
  const normalized = value.trim().toLowerCase()
  const command = COMMAND_ALIASES[normalized]
  if (!command) {
    throw new Error(
      `unsupported command '${value}' (use eval, inspect, report, ci-gate, ci-comment, version, or none)`,
    )
  }
  return command
}

/**
 * Splits extra CLI arguments with shell-style single/double quotes and
 * backslash escapes. No variable expansion or globbing is performed.
 */
export function splitArgs(value: string): string[] {
  const args: string[] = []
  let current = ""
  let tokenStarted = false
  let quote: "'" | '"' | null = null

  for (let i = 0; i < value.length; i += 1) {
    const char = value[i]
    if (quote) {
      if (char === quote) {
        quote = null
      } else if (char === "\\" && quote === '"' && i + 1 < value.length) {
        i += 1
        current += value[i]
      } else {
        current += char
      }
      tokenStarted = true
      continue
    }
    if (char === "'" || char === '"') {
      quote = char
      tokenStarted = true
      continue
    }
    if (char === "\\" && i + 1 < value.length) {
      i += 1
      current += value[i]
      tokenStarted = true
      continue
    }
    if (/\s/.test(char)) {
      if (tokenStarted) {
        args.push(current)
        current = ""
        tokenStarted = false
      }
      continue
    }
    current += char
    tokenStarted = true
  }
  if (quote) {
    throw new Error("unterminated quote in args input")
  }
  if (tokenStarted) {
    args.push(current)
  }
  return args
}

export function resolveInputs(env: NodeJS.ProcessEnv = process.env): ActionInputs {
  return {
    version: readInput(env, "version", "latest") || "latest",
    command: parseCommand(readInput(env, "command", "eval") || "eval"),
    evaluation: readInput(env, "evaluation", "eval.yaml") || "eval.yaml",
    out: readInput(env, "out", "runs") || "runs",
    run: readInput(env, "run", "latest") || "latest",
    format: readInput(env, "format", ""),
    output: readInput(env, "output", ""),
    policy: readInput(env, "policy", ".agore/gate.yaml") || ".agore/gate.yaml",
    quiet: parseBooleanInput(readInput(env, "quiet", "true") || "true", "quiet"),
    summary: parseBooleanInput(readInput(env, "summary", "true") || "true", "summary"),
    githubToken: readInput(env, "github-token", ""),
    args: splitArgs(readInput(env, "args", "")),
  }
}
