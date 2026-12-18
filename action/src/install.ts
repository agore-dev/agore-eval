import crypto from "node:crypto"
import fs from "node:fs"
import os from "node:os"
import path from "node:path"
import { execFile } from "node:child_process"
import { promisify } from "node:util"

const execFileAsync = promisify(execFile)

const DEFAULT_RELEASE_BASE_URL = "https://github.com/agore-dev/agore-eval/releases/download"
const DEFAULT_RELEASES_URL = "https://github.com/agore-dev/agore-eval/releases"
const LATEST_TIMEOUT_MS = 30_000
const DOWNLOAD_TIMEOUT_MS = 300_000
const DOWNLOAD_RETRIES = 3

export interface PlatformTarget {
  os: "linux" | "darwin"
  arch: "amd64" | "arm64"
}

export interface InstallOptions {
  version: string
  env?: NodeJS.ProcessEnv
  log?: (message: string) => void
  fetchImpl?: typeof fetch
}

export interface InstalledBinary {
  version: string
  bin: string
}

export function detectPlatformTarget(
  platform: NodeJS.Platform | string = process.platform,
  arch: string = process.arch,
): PlatformTarget {
  let os: PlatformTarget["os"]
  switch (platform) {
    case "linux":
      os = "linux"
      break
    case "darwin":
      os = "darwin"
      break
    default:
      throw new Error(`unsupported runner OS: ${platform} (supported: Linux, macOS)`)
  }
  let mappedArch: PlatformTarget["arch"]
  switch (arch) {
    case "x64":
    case "amd64":
      mappedArch = "amd64"
      break
    case "arm64":
    case "aarch64":
      mappedArch = "arm64"
      break
    default:
      throw new Error(`unsupported runner architecture: ${arch} (supported: amd64, arm64)`)
  }
  return { os, arch: mappedArch }
}

export function releaseBaseUrl(env: NodeJS.ProcessEnv = process.env): string {
  const configured = (env.AGORE_EVAL_RELEASE_BASE_URL ?? "").trim()
  return (configured || DEFAULT_RELEASE_BASE_URL).replace(/\/+$/, "")
}

export function releasesUrl(env: NodeJS.ProcessEnv = process.env): string {
  const configured = (env.AGORE_EVAL_RELEASES_URL ?? "").trim()
  return (configured || DEFAULT_RELEASES_URL).replace(/\/+$/, "")
}

export async function resolveLatestVersion(
  base: string,
  fetchImpl: typeof fetch = fetch,
): Promise<string> {
  const response = await fetchImpl(`${base.replace(/\/+$/, "")}/latest`, {
    redirect: "follow",
    signal: AbortSignal.timeout(LATEST_TIMEOUT_MS),
  })
  if (!response.ok) {
    throw new Error(`failed to resolve the latest agore-eval release: HTTP ${response.status}`)
  }
  const effective = response.url || `${base.replace(/\/+$/, "")}/latest`
  const segment = effective.replace(/\/+$/, "").split("/").pop() ?? ""
  if (!/^v[0-9]/.test(segment)) {
    throw new Error(`could not resolve the latest release tag from ${effective}`)
  }
  return segment
}

export async function normalizeVersion(
  requested: string,
  base: string,
  fetchImpl: typeof fetch = fetch,
): Promise<string> {
  const value = requested.trim()
  if (!value || value === "latest") {
    return resolveLatestVersion(base, fetchImpl)
  }
  if (/^v[0-9]/.test(value)) return value
  if (/^[0-9]/.test(value)) return `v${value}`
  throw new Error(`invalid version '${requested}': use a release tag such as v0.1.0 or latest`)
}

export function releaseAssetName(version: string, target: PlatformTarget): string {
  return `agore-eval_${version.replace(/^v/, "")}_${target.os}_${target.arch}.tar.gz`
}

export function parseChecksum(checksumsText: string, asset: string): string {
  for (const line of checksumsText.split(/\r?\n/)) {
    const fields = line.trim().split(/\s+/)
    if (fields.length < 2) continue
    const hash = fields[0]
    const name = fields.slice(1).join(" ").replace(/^\*/, "")
    if (name === asset && /^[0-9a-fA-F]{64}$/.test(hash)) {
      return hash.toLowerCase()
    }
  }
  throw new Error(`checksum for ${asset} is missing from checksums.txt`)
}

export function sha256File(file: string): string {
  return crypto.createHash("sha256").update(fs.readFileSync(file)).digest("hex")
}

export function verifyChecksum(file: string, asset: string, expected: string): void {
  const actual = sha256File(file)
  if (actual.toLowerCase() !== expected.toLowerCase()) {
    throw new Error(`checksum mismatch for ${asset}: expected ${expected}, got ${actual}`)
  }
}

async function downloadFile(
  url: string,
  destination: string,
  fetchImpl: typeof fetch = fetch,
): Promise<void> {
  let lastError: unknown
  for (let attempt = 1; attempt <= DOWNLOAD_RETRIES; attempt += 1) {
    try {
      const response = await fetchImpl(url, {
        redirect: "follow",
        signal: AbortSignal.timeout(DOWNLOAD_TIMEOUT_MS),
      })
      if (!response.ok) {
        throw new Error(`HTTP ${response.status}`)
      }
      const body = Buffer.from(await response.arrayBuffer())
      fs.writeFileSync(destination, body)
      return
    } catch (error) {
      lastError = error
      if (attempt < DOWNLOAD_RETRIES) {
        await new Promise((resolve) => setTimeout(resolve, 1000))
      }
    }
  }
  const reason = lastError instanceof Error ? lastError.message : String(lastError)
  throw new Error(`failed to download ${url}: ${reason}`)
}

async function extractBinary(archive: string, destinationDir: string): Promise<string> {
  fs.mkdirSync(destinationDir, { recursive: true })
  try {
    await execFileAsync("tar", ["-xzf", archive, "-C", destinationDir, "agore-eval"])
  } catch (error) {
    const detail = error instanceof Error ? error.message : String(error)
    throw new Error(`failed to extract agore-eval from ${path.basename(archive)}: ${detail}`)
  }
  const extracted = path.join(destinationDir, "agore-eval")
  if (!fs.existsSync(extracted)) {
    throw new Error(`extracted archive does not contain agore-eval`)
  }
  return extracted
}

function addToGitHubPath(installDir: string, env: NodeJS.ProcessEnv): void {
  const pathFile = (env.GITHUB_PATH ?? "").trim()
  if (!pathFile) return
  const existing = fs.existsSync(pathFile) ? fs.readFileSync(pathFile, "utf8") : ""
  if (existing.split(/\r?\n/).includes(installDir)) return
  fs.mkdirSync(path.dirname(pathFile), { recursive: true })
  fs.appendFileSync(pathFile, `${installDir}\n`)
}

export async function installBinary(options: InstallOptions): Promise<InstalledBinary> {
  const env = options.env ?? process.env
  const log = options.log ?? (() => {})
  const fetchImpl = options.fetchImpl ?? fetch
  const target = detectPlatformTarget()
  const base = releaseBaseUrl(env)
  const version = await normalizeVersion(options.version, releasesUrl(env), fetchImpl)

  const toolRoot = (env.RUNNER_TEMP ?? "").trim() || fs.mkdtempSync(path.join(os.tmpdir(), "agore-eval-tools-"))
  const installDir = path.join(toolRoot, "agore-eval", version, `${target.os}-${target.arch}`)
  const bin = path.join(installDir, "agore-eval")

  let cached = false
  try {
    fs.accessSync(bin, fs.constants.X_OK)
    cached = true
  } catch {
    cached = false
  }

  if (!cached) {
    const asset = releaseAssetName(version, target)
    const downloadBase = `${base}/${version}`
    const tempDir = fs.mkdtempSync(path.join(os.tmpdir(), "agore-eval-action-"))
    try {
      const checksumsFile = path.join(tempDir, "checksums.txt")
      const archiveFile = path.join(tempDir, asset)
      await downloadFile(`${downloadBase}/checksums.txt`, checksumsFile, fetchImpl)
      await downloadFile(`${downloadBase}/${asset}`, archiveFile, fetchImpl)
      const expected = parseChecksum(fs.readFileSync(checksumsFile, "utf8"), asset)
      verifyChecksum(archiveFile, asset, expected)
      const extracted = await extractBinary(archiveFile, path.join(tempDir, "extract"))
      fs.mkdirSync(installDir, { recursive: true })
      const staged = `${bin}.new`
      fs.copyFileSync(extracted, staged)
      fs.chmodSync(staged, 0o755)
      fs.renameSync(staged, bin)
      log(`installed agore-eval ${version} (${target.os}/${target.arch})`)
    } finally {
      fs.rmSync(tempDir, { recursive: true, force: true })
    }
  } else {
    log(`using cached agore-eval ${version} at ${bin}`)
  }

  try {
    const { stdout } = await execFileAsync(bin, ["version"])
    const line = stdout.trim()
    if (line) log(line)
  } catch (error) {
    const detail = error instanceof Error ? error.message : String(error)
    throw new Error(`installed agore-eval binary could not run: ${detail}`)
  }

  addToGitHubPath(installDir, env)
  return { version, bin }
}
