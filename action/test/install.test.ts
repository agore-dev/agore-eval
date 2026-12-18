import test from "node:test"
import assert from "node:assert/strict"
import crypto from "node:crypto"
import fs from "node:fs"
import os from "node:os"
import path from "node:path"
import {
  detectPlatformTarget,
  installBinary,
  normalizeVersion,
  parseChecksum,
  releaseAssetName,
  releaseBaseUrl,
  releasesUrl,
  resolveLatestVersion,
  sha256File,
  verifyChecksum,
} from "../src/install.ts"
import { FAKE_BINARY_SCRIPT, makeTarGz, startReleaseServer } from "./helpers.ts"

test("detectPlatformTarget maps supported runners and rejects others", () => {
  assert.deepEqual(detectPlatformTarget("linux", "x64"), { os: "linux", arch: "amd64" })
  assert.deepEqual(detectPlatformTarget("linux", "arm64"), { os: "linux", arch: "arm64" })
  assert.deepEqual(detectPlatformTarget("darwin", "x64"), { os: "darwin", arch: "amd64" })
  assert.deepEqual(detectPlatformTarget("darwin", "arm64"), { os: "darwin", arch: "arm64" })
  assert.deepEqual(detectPlatformTarget("linux", "amd64"), { os: "linux", arch: "amd64" })
  assert.throws(() => detectPlatformTarget("win32", "x64"), /unsupported runner OS: win32/)
  assert.throws(() => detectPlatformTarget("linux", "ia32"), /unsupported runner architecture: ia32/)
})

test("release URLs default to GitHub Releases and can be overridden", () => {
  assert.equal(releaseBaseUrl({}), "https://github.com/agore-dev/agore-eval/releases/download")
  assert.equal(
    releaseBaseUrl({ AGORE_EVAL_RELEASE_BASE_URL: "http://127.0.0.1:8080/releases//" }),
    "http://127.0.0.1:8080/releases",
  )
  assert.equal(releasesUrl({}), "https://github.com/agore-dev/agore-eval/releases")
  assert.equal(
    releasesUrl({ AGORE_EVAL_RELEASES_URL: "http://127.0.0.1:8080/releases/" }),
    "http://127.0.0.1:8080/releases",
  )
})

test("releaseAssetName strips the v prefix and uses goreleaser names", () => {
  assert.equal(
    releaseAssetName("v0.1.0", { os: "linux", arch: "amd64" }),
    "agore-eval_0.1.0_linux_amd64.tar.gz",
  )
  assert.equal(
    releaseAssetName("0.1.0", { os: "darwin", arch: "arm64" }),
    "agore-eval_0.1.0_darwin_arm64.tar.gz",
  )
})

test("normalizeVersion accepts tags, bare versions, and latest", async () => {
  assert.equal(await normalizeVersion("v0.2.0", "https://example.invalid"), "v0.2.0")
  assert.equal(await normalizeVersion("0.2.0", "https://example.invalid"), "v0.2.0")
  await assert.rejects(normalizeVersion("nightly", "https://example.invalid"), /invalid version/)
  const fakeFetch = (async () => {
    const response = new Response("", { status: 200 })
    Object.defineProperty(response, "url", {
      value: "https://github.com/agore-dev/agore-eval/releases/tag/v0.3.0",
    })
    return response
  }) as typeof fetch
  assert.equal(await normalizeVersion("latest", "https://example.invalid", fakeFetch), "v0.3.0")
  assert.equal(await resolveLatestVersion("https://example.invalid", fakeFetch), "v0.3.0")
})

test("parseChecksum and verifyChecksum validate asset integrity", () => {
  const asset = "agore-eval_0.1.0_linux_amd64.tar.gz"
  const checksums = [
    `${"b".repeat(64)}  other.tar.gz`,
    `${"a".repeat(64)}  ${asset}`,
    "",
  ].join("\n")
  assert.equal(parseChecksum(checksums, asset), "a".repeat(64))
  assert.equal(parseChecksum(`${"c".repeat(64)} *${asset}\n`, asset), "c".repeat(64))
  assert.throws(() => parseChecksum(checksums, "missing.tar.gz"), /checksum for missing.tar.gz is missing/)

  const work = fs.mkdtempSync(path.join(os.tmpdir(), "agore-eval-checksum-"))
  try {
    const file = path.join(work, "asset")
    fs.writeFileSync(file, "payload")
    const digest = crypto.createHash("sha256").update("payload").digest("hex")
    assert.equal(sha256File(file), digest)
    verifyChecksum(file, asset, digest)
    assert.throws(() => verifyChecksum(file, asset, "0".repeat(64)), /checksum mismatch for/)
  } finally {
    fs.rmSync(work, { recursive: true, force: true })
  }
})

test("installBinary downloads, verifies, extracts, and caches the binary", async (t) => {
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
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), "agore-eval-install-"))
  try {
    const githubPath = path.join(temp, "github-path")
    const logs: string[] = []
    const env = {
      RUNNER_TEMP: path.join(temp, "tool"),
      GITHUB_PATH: githubPath,
      AGORE_EVAL_RELEASE_BASE_URL: server.url,
    }
    const installed = await installBinary({
      version: "9.9.9",
      env,
      log: (message) => logs.push(message),
    })
    assert.equal(installed.version, version)
    assert.ok(fs.statSync(installed.bin).mode & 0o111)
    assert.match(logs.join("\n"), /installed agore-eval v9\.9\.9/)
    assert.match(logs.join("\n"), /fake agore-eval 9\.9\.9/)
    assert.equal(fs.readFileSync(githubPath, "utf8"), `${path.dirname(installed.bin)}\n`)
    assert.ok(server.requests.includes(`/${version}/checksums.txt`))
    assert.ok(server.requests.includes(`/${version}/${asset}`))

    const requestCount = server.requests.length
    const cached = await installBinary({
      version,
      env,
      log: (message) => logs.push(message),
    })
    assert.equal(cached.bin, installed.bin)
    assert.equal(server.requests.length, requestCount)
    assert.match(logs.join("\n"), /using cached agore-eval v9\.9\.9/)
  } finally {
    await server.close()
    fs.rmSync(temp, { recursive: true, force: true })
  }
})

test("installBinary rejects checksum mismatches without installing", async (t) => {
  if (process.platform !== "linux" && process.platform !== "darwin") {
    t.skip("installer supports Linux and macOS")
    return
  }
  const target = detectPlatformTarget()
  const version = "v9.9.9"
  const asset = releaseAssetName(version, target)
  const archive = makeTarGz(FAKE_BINARY_SCRIPT)
  const server = await startReleaseServer({
    [`/${version}/checksums.txt`]: { body: `${"0".repeat(64)}  ${asset}\n` },
    [`/${version}/${asset}`]: { body: archive },
  })
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), "agore-eval-install-bad-"))
  try {
    const env = {
      RUNNER_TEMP: path.join(temp, "tool"),
      GITHUB_PATH: path.join(temp, "github-path"),
      AGORE_EVAL_RELEASE_BASE_URL: server.url,
    }
    await assert.rejects(
      installBinary({ version, env }),
      /checksum mismatch for agore-eval_9\.9\.9_/,
    )
    const bin = path.join(temp, "tool", "agore-eval", version, `${target.os}-${target.arch}`, "agore-eval")
    assert.equal(fs.existsSync(bin), false)
    assert.equal(fs.existsSync(env.GITHUB_PATH), false)
  } finally {
    await server.close()
    fs.rmSync(temp, { recursive: true, force: true })
  }
})
