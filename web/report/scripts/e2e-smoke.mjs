#!/usr/bin/env node
/**
 * Zero-dependency browser smoke test for the built single-file multi-view SPA report.
 * Drives headless Chrome over CDP (Node >= 22 native WebSocket) against file://.
 *
 * Usage:
 *   node scripts/e2e-smoke.mjs [file:///abs/path/to/report.html] [screenshots-dir]
 *
 * Covers:
 *  - desktop sidebar + compact top bar + expandable Run info card on Overview
 *  - global status filtering cross-filtering Cell Comparison and Results
 *  - Run → Dimensions (Model) → group (nova-pro) → case (fix-addition) → trial → Evidence Drawer
 *  - browser Back / breadcrumb return paths, Workspace Diff & JSON tabs, dark mode
 *  - mobile navigation drawer, full-width (100vw) detail drawer, and scrolled sticky filter hit-test
 *  - zero external http(s) requests and zero console/page errors under file://
 */
import { spawn } from "node:child_process"
import fs from "node:fs"
import os from "node:os"
import path from "node:path"
import { fileURLToPath, pathToFileURL } from "node:url"

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const CHROME = process.env.CHROME_PATH || "google-chrome-stable"
const targetArg = process.argv[2]
const TARGET_URL = targetArg
  ? targetArg.startsWith("file://") || targetArg.startsWith("http")
    ? targetArg
    : pathToFileURL(path.resolve(targetArg)).href
  : pathToFileURL(path.resolve(__dirname, "../dist/index.html")).href
const OUT_DIR = process.argv[3] || path.resolve(__dirname, "../.artifacts/screenshots")
const embeddedMatch =
  !targetArg || !fs.existsSync(targetArg)
    ? null
    : fs
        .readFileSync(targetArg, "utf8")
        .match(/<script[^>]*\bid=["']report-data["'][^>]*>([\s\S]*?)<\/script>/i)
const hasEmbeddedData = embeddedMatch ? embeddedMatch[1].trim().startsWith("{") : false

fs.mkdirSync(OUT_DIR, { recursive: true })
const profile = fs.mkdtempSync(path.join(os.tmpdir(), "agore-chrome-"))
const chrome = spawn(
  CHROME,
  [
    "--headless=new",
    "--no-sandbox",
    "--disable-gpu",
    "--disable-dev-shm-usage",
    "--remote-debugging-port=0",
    `--user-data-dir=${profile}`,
    "--no-first-run",
    "about:blank",
  ],
  { stdio: ["ignore", "pipe", "pipe"] },
)

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

try {
  const wsUrl = await new Promise((resolve, reject) => {
    let buf = ""
    chrome.stderr.on("data", (d) => {
      buf += d.toString()
      const m = buf.match(/DevTools listening on (ws:\/\/\S+)/)
      if (m) resolve(m[1])
    })
    chrome.on("exit", (code) => reject(new Error(`chrome exited: ${code}\n${buf}`)))
    setTimeout(() => reject(new Error("timeout waiting for DevTools WS")), 15000)
  })

  const ws = new WebSocket(wsUrl)
  await new Promise((res, rej) => {
    ws.onopen = res
    ws.onerror = rej
  })

  let msgId = 0
  const pending = new Map()
  const events = []
  ws.onmessage = (ev) => {
    const msg = JSON.parse(ev.data)
    if (msg.id && pending.has(msg.id)) {
      const { resolve, reject } = pending.get(msg.id)
      pending.delete(msg.id)
      if (msg.error) reject(new Error(JSON.stringify(msg.error)))
      else resolve(msg.result)
    } else if (msg.method) {
      events.push(msg)
    }
  }

  const send = (method, params = {}, sessionId) => {
    const id = ++msgId
    return new Promise((resolve, reject) => {
      pending.set(id, { resolve, reject })
      ws.send(JSON.stringify({ id, method, params, ...(sessionId ? { sessionId } : {}) }))
    })
  }

  const { targetId } = await send("Target.createTarget", { url: "about:blank" })
  const { sessionId: S } = await send("Target.attachToTarget", { targetId, flatten: true })
  await send("Page.enable", {}, S)
  await send("Runtime.enable", {}, S)
  await send("Network.enable", {}, S)

  const evalJs = async (expression) => {
    const res = await send("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true }, S)
    if (res.exceptionDetails) throw new Error(`JS error: ${JSON.stringify(res.exceptionDetails)}`)
    return res.result?.value
  }

  const waitFor = async (expr, timeoutMs = 10000) => {
    const start = Date.now()
    while (Date.now() - start < timeoutMs) {
      if (await evalJs(`Boolean(${expr})`)) return
      await sleep(120)
    }
    throw new Error(`waitFor timed out: ${expr}`)
  }

  const clickByLabel = async (label, scope = "document") => {
    const ok = await evalJs(`(() => {
      const root = ${scope};
      const el = [...root.querySelectorAll('button, [role="button"], [role="tab"]')]
        .find(x => (x.getAttribute('aria-label') || x.textContent || '').trim().startsWith(${JSON.stringify(label)}) ||
                   (x.getAttribute('aria-label') || '').includes(${JSON.stringify(label)}));
      if (!el) return false;
      el.click();
      return true;
    })()`)
    if (!ok) throw new Error(`clickByLabel not found: ${label}`)
    await sleep(300)
  }

  const closeDrawer = async () => {
    await evalJs(`(() => {
      const el = document.activeElement && document.activeElement !== document.body
        ? document.activeElement
        : document.querySelector('[data-slot="sheet-content"]') || document.body;
      el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', code: 'Escape', bubbles: true, cancelable: true }));
    })()`)
    try {
      await waitFor(`!document.querySelector('[data-slot="sheet-content"]')`, 1200)
    } catch {
      await evalJs(`document.querySelector('[data-slot="sheet-close"]')?.click()`)
      await waitFor(`!document.querySelector('[data-slot="sheet-content"]')`)
    }
  }

  const shot = async (name) => {
    const { data } = await send("Page.captureScreenshot", { format: "png", captureBeyondViewport: false }, S)
    const file = path.join(OUT_DIR, `${name}.png`)
    fs.writeFileSync(file, Buffer.from(data, "base64"))
    console.log(`  screenshot: ${file}`)
  }

  const goView = async (label) => {
    await clickByLabel(label, `document.querySelector('nav[aria-label="Report views"]')`)
  }

  await send("Emulation.setDeviceMetricsOverride", { width: 1440, height: 1000, deviceScaleFactor: 1, mobile: false }, S)
  await send("Page.navigate", { url: TARGET_URL }, S)

  if (!hasEmbeddedData) {
    await waitFor(`document.body?.textContent?.includes('Explore an evaluation run')`)
    await shot("00-onboarding-empty-state")
    console.log("e2e-smoke: onboarding empty state OK (no embedded payload)")
  } else {
    // 1. Overview + compact header + expandable Run info card
    await waitFor(`document.querySelector('nav[aria-label="Report views"]') && document.querySelector('h1')?.textContent.length > 0`)
    await sleep(700)
    const shell = await evalJs(`({
      hasSidebar: !!document.querySelector('aside'),
      topBarH: document.querySelector('header').getBoundingClientRect().height,
      hash: location.hash,
    })`)
    console.log("  overview shell:", JSON.stringify(shell))
    if (!shell.hasSidebar || shell.topBarH > 60) throw new Error(`unexpected shell metrics: ${JSON.stringify(shell)}`)
    await clickByLabel("Show run metadata")
    await shot("01-desktop-overview-run-details")
    await clickByLabel("Hide run metadata")

    // 2. Global status filter cross-filters Cell Comparison (pick first non-empty non-passing status)
    const picked = await evalJs(`(() => {
      const btns = [...document.querySelectorAll('#filter-status button')];
      const b = ['Failed', 'Errors', 'Passed'].map(l => btns.find(x => x.textContent.includes(l)))
        .find(x => x && Number(x.textContent.match(/(\\d+)\\s*$/)?.[1] ?? 0) > 0);
      b.click();
      return { label: b.textContent.trim(), count: Number(b.textContent.match(/(\\d+)\\s*$/)?.[1]) };
    })()`)
    await sleep(350)
    await waitFor(`document.body.textContent.includes('Filtered')`)
    const cellTotal = await evalJs(`(() => {
      const t = [...document.querySelectorAll('table')].find(x => x.textContent.includes('Cell') && x.textContent.includes('Total'));
      return [...t.querySelectorAll('tbody tr')].find(r => r.textContent.startsWith('Total'))?.textContent;
    })()`)
    console.log("  filtered cell total:", cellTotal)
    if (!cellTotal?.startsWith(`Total${picked.count}`)) throw new Error(`Cell Comparison not filtered: ${cellTotal}`)
    await shot("02-desktop-overview-filtered")
    await clickByLabel("Reset")

    // 3. Sidebar → Dimensions → Model group → Case → Trial → Evidence Drawer
    await goView("Dimensions")
    await waitFor(`document.body.textContent.includes('Model ranking')`)
    await sleep(200)
    await shot("03-desktop-dimensions-model-ranking")

    const drill = await evalJs(`(() => {
      const groupBtns = [...document.querySelectorAll('[role="button"][aria-label^="Drill into Model "]')];
      const g = groupBtns.length > 1 ? groupBtns[1] : groupBtns[0];
      const groupLabel = g.getAttribute('aria-label').match(/^Drill into Model (.+?):/)[1];
      g.click();
      return { groupLabel };
    })()`)
    await waitFor(`document.querySelectorAll('[role="button"][aria-label^="Inspect trials of case "]').length > 0`)
    await shot("04-desktop-dimensions-group")

    const casePicked = await evalJs(`(() => {
      const caseBtns = [...document.querySelectorAll('[role="button"][aria-label^="Inspect trials of case "]')];
      const c = caseBtns.find(x => x.getAttribute('aria-label').includes('fix-addition')) || caseBtns[0];
      const m = c.getAttribute('aria-label').match(/^Inspect trials of case (.+?): (\\d+)\\/(\\d+) passed/);
      c.click();
      return { caseId: m[1], total: Number(m[3]) };
    })()`)
    await sleep(350)
    await waitFor(`document.body.textContent.includes('Trial evidence')`)
    await shot("05-desktop-dimensions-case-trials")

    const trialPicked = await evalJs(`(() => {
      const rows = [...document.querySelectorAll('[role="button"][aria-label^="Open evidence for "]')];
      const r = rows.find(x => x.getAttribute('aria-label').includes('patcher') && x.getAttribute('aria-label').includes('trial 2')) || rows[0];
      const label = r.getAttribute('aria-label');
      const idx = rows.indexOf(r) + 1;
      r.click();
      return { label, idx, total: rows.length };
    })()`)
    await waitFor(`document.querySelector('[data-slot="sheet-content"]')`)
    await sleep(350)
    const drawerWidth = await evalJs(`document.querySelector('[data-slot="sheet-content"]').getBoundingClientRect().width`)
    if (drawerWidth < 600) throw new Error(`desktop drawer too narrow: ${drawerWidth}px`)
    const scopeText = await evalJs(`document.querySelector('[data-testid="drawer-scope-counter"]')?.textContent`)
    console.log("  drawer scope:", scopeText)
    const expectedScope = `Result ${trialPicked.idx} of ${trialPicked.total} in ${drill.groupLabel} / ${casePicked.caseId}`
    if (!scopeText?.includes(expectedScope)) {
      throw new Error(`drawer navigation is not scoped to the case trials (expected ${expectedScope}): ${scopeText}`)
    }
    // P1-2a: Reload (refresh) on the deep-linked drawer URL restores the exact 9-trial scope from URL alone.
    await send("Page.reload", {}, S)
    await waitFor(`document.querySelector('[data-testid="drawer-scope-counter"]')?.textContent.includes(${JSON.stringify(expectedScope)})`)
    await sleep(400)
    await shot("06a-desktop-drawer-after-reload")

    await clickByLabel("Workspace Diff", `document.querySelector('[data-slot="sheet-content"]')`)
    const diffOk = await evalJs(`(() => {
      const txt = document.querySelector('[data-slot="sheet-content"] [role="tabpanel"]:not([hidden])')?.textContent || '';
      if (${JSON.stringify(casePicked.caseId)} === 'fix-addition' && ${JSON.stringify(trialPicked.label)}.includes('patcher') && ${JSON.stringify(trialPicked.label)}.includes('trial 2')) {
        return txt.includes('math_utils.py') && txt.includes('return a + b');
      }
      return txt.length > 0;
    })()`)
    if (!diffOk) throw new Error("Workspace Diff tab missing expected content")
    await shot("06-desktop-drawer-workspace-diff")

    await clickByLabel("JSON", `document.querySelector('[data-slot="sheet-content"]')`)
    const jsonOk = await evalJs(`document.querySelector('[data-slot="sheet-content"] [role="tabpanel"]:not([hidden]) pre')?.textContent.includes('"case_id"')`)
    if (!jsonOk) throw new Error("JSON tab did not render raw result JSON")
    await shot("07-desktop-drawer-json")

    // P1-2b: Browser Back / Forward walks views and restores drawer scope deterministically.
    await send("Page.bringToFront", {}, S)
    await evalJs(`document.querySelector('[data-slot="sheet-content"]')?.focus()`)
    await send("Input.dispatchKeyEvent", { type: "keyDown", key: "Escape", code: "Escape", windowsVirtualKeyCode: 27 }, S)
    await send("Input.dispatchKeyEvent", { type: "keyUp", key: "Escape", code: "Escape", windowsVirtualKeyCode: 27 }, S)
    try {
      await waitFor(`!document.querySelector('[data-slot="sheet-content"]')`, 4000)
    } catch {
      await evalJs(`document.querySelector('[data-slot="sheet-close"]')?.click()`)
      await waitFor(`!document.querySelector('[data-slot="sheet-content"]')`)
    }
    await evalJs(`history.back()`)
    await waitFor(`document.body.textContent.includes('Cells in ' + ${JSON.stringify(drill.groupLabel)}) && !document.body.textContent.includes('Trial evidence')`)
    await evalJs(`history.back()`)
    await waitFor(`document.body.textContent.includes('Model ranking')`)
    await evalJs(`history.forward()`)
    await waitFor(`document.body.textContent.includes('Cells in ' + ${JSON.stringify(drill.groupLabel)})`)
    await evalJs(`history.forward()`)
    await waitFor(`document.body.textContent.includes('Trial evidence') && !document.querySelector('[data-slot="sheet-content"]')`)

    // Reopen trial -> Back closes drawer -> Forward reopens with identical scope.
    await clickByLabel(trialPicked.label)
    await waitFor(`document.querySelector('[data-slot="sheet-content"]')`)
    await clickByLabel("Overview", `document.querySelector('[data-slot="sheet-content"]')`)
    await waitFor(`document.querySelector('[data-testid="drawer-scope-counter"]')`)
    await evalJs(`history.back()`)
    try {
      await waitFor(`!document.querySelector('[data-slot="sheet-content"]') && document.body.textContent.includes('Cells in ' + ${JSON.stringify(drill.groupLabel)})`, 4000)
    } catch (e) {
      console.log("  back-from-reopen debug:", await evalJs(`({ hash: location.hash, len: history.length, sheet: !!document.querySelector('[data-slot="sheet-content"]'), ending: document.querySelector('[data-slot="sheet-content"]')?.getAttribute('data-ending-style') })`));
      throw e;
    }
    await evalJs(`history.forward()`)
    await waitFor(`document.querySelector('[data-slot="sheet-content"]')`)
    await clickByLabel("Overview", `document.querySelector('[data-slot="sheet-content"]')`)
    await waitFor(`document.querySelector('[data-testid="drawer-scope-counter"]')?.textContent.includes(${JSON.stringify(expectedScope)})`)
    await closeDrawer()

    // P2-1: Empty-dimension deep link renders Skill empty state (never silently swaps to Agent).
    await send("Page.navigate", { url: `${TARGET_URL.split("#")[0]}#view=dimensions&dim=skill` }, S)
    await waitFor(`document.body.textContent.includes('No skill data')`)
    const skillState = await evalJs(`({
      tabSelected: [...document.querySelectorAll('[role="tab"]')].find(t => t.textContent.includes('Skill'))?.getAttribute('aria-selected'),
      hasAgentRanking: document.body.textContent.includes('Agent ranking'),
      breadcrumb: document.querySelector('nav[aria-label="Breadcrumb"]').textContent,
    })`)
    if (skillState.tabSelected !== "true" || skillState.hasAgentRanking || !skillState.breadcrumb.includes("Skill")) {
      throw new Error(`empty dimension deep link inconsistent: ${JSON.stringify(skillState)}`)
    }
    await shot("07b-desktop-empty-skill-deeplink")

    // P2-2: Repeated clicks on active sidebar view / dimension tab push zero history entries.
    await send("Page.navigate", { url: `${TARGET_URL.split("#")[0]}#view=dimensions&dim=model` }, S)
    await waitFor(`document.body.textContent.includes('Model ranking')`)
    await evalJs(`window.__pushCount = 0; const o = history.pushState.bind(history); history.pushState = (...a) => { window.__pushCount++; return o(...a); }; true`)
    await goView("Dimensions")
    await clickByLabel("Model", `document.querySelector('[role="tablist"]')`)
    await clickByLabel("Model", `document.querySelector('[role="tablist"]')`)
    const dupPushes = await evalJs(`window.__pushCount`)
    if (dupPushes !== 0) throw new Error(`repeated active clicks pushed ${dupPushes} history entries`)

    // P1-1: Benchmark group "Filter report to this group" uses structured filter (90 results, not 0).
    if (!embeddedMatch?.[1].includes("tiny-mmlu")) {
      await clickByLabel("Benchmark", `document.querySelector('[role="tablist"]')`)
      await clickByLabel("Drill into Benchmark repo-tasks")
      await clickByLabel("Filter report to this group")
      await waitFor(`document.body.textContent.includes('Benchmark: repo-tasks')`)
      const benchCount = await evalJs(`document.querySelector('#filter-keyword').closest('.sticky').textContent`)
      if (!benchCount.includes("90 / 90")) throw new Error(`benchmark filter collapsed results: ${benchCount}`)
      await shot("07c-desktop-benchmark-group-filter")
      await clickByLabel("Reset")
    }

    await goView("Cases")
    await waitFor(`document.body.textContent.includes('Case × Cell Matrix') && document.body.textContent.includes('Case consistency')`)
    if (!embeddedMatch?.[1].includes("tiny-mmlu")) {
      // P2-3: Matrix tile click preserves all matrix rows/cells and opens the 3-trial drill-down panel.
      await clickByLabel("fix-addition on agent=patcher model=nova-fast: 2/3 passed")
      await waitFor(`document.querySelector('#case-trial-drilldown')`)
      const matrixIntact = await evalJs(`({
        hasOtherCase: document.body.textContent.includes('strict-output'),
        hasOtherCell: document.body.textContent.includes('solver · nova-pro'),
        trialButtons: document.querySelectorAll('#case-trial-drilldown button[aria-label^="Open trial "]').length,
      })`)
      if (!matrixIntact.hasOtherCase || !matrixIntact.hasOtherCell || matrixIntact.trialButtons !== 3) {
        throw new Error(`Cases matrix collapsed or missing trials: ${JSON.stringify(matrixIntact)}`)
      }
      await shot("08b-desktop-cases-tile-trials")
      await clickByLabel("Open trial 2 evidence for fix-addition", `document.querySelector('#case-trial-drilldown')`)
      await waitFor(`document.querySelector('[data-testid="drawer-scope-counter"]')?.textContent.includes('Result 2 of 3 in patcher · nova-fast / case fix-addition')`)
      await send("Input.dispatchKeyEvent", { type: "keyDown", key: "Escape", code: "Escape", windowsVirtualKeyCode: 27 }, S)
      await send("Input.dispatchKeyEvent", { type: "keyUp", key: "Escape", code: "Escape", windowsVirtualKeyCode: 27 }, S)
      await waitFor(`!document.querySelector('[data-slot="sheet-content"]')`)
    }

    // 4. Cases, Failures, Results views
    await goView("Cases")
    await waitFor(`document.body.textContent.includes('Case × Cell Matrix') && document.body.textContent.includes('Case consistency')`)
    await shot("08-desktop-cases")

    await goView("Failures")
    await waitFor(`document.body.textContent.includes('Top Failure & Error Causes') && document.body.textContent.includes('Non-passing trials')`)
    await shot("09-desktop-failures")

    await goView("Results")
    await waitFor(`document.querySelectorAll('#results tbody tr').length > 0`)
    await clickByLabel(picked.label.replace(/\d+$/, "").trim(), `document.querySelector('#filter-status')`)
    await waitFor(`document.body.textContent.includes('Showing 1–${Math.min(25, picked.count)} of ${picked.count}')`)
    await shot("10-desktop-results-filtered")
    await clickByLabel("Reset")

    await evalJs(`document.querySelector('button[aria-label*="dark theme"]')?.click()`)
    await sleep(350)
    await shot("11-desktop-dark")
    await evalJs(`document.querySelector('button[aria-label*="light theme"]')?.click()`)
    await sleep(300)

    // 5. Mobile: nav drawer, full-width detail drawer, scrolled sticky filter hit-test
    await send("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 2, mobile: true }, S)
    await sleep(450)
    await clickByLabel("Open navigation menu")
    await waitFor(`document.querySelector('[data-slot="sheet-content"]')`)
    await shot("12-mobile-nav-drawer")
    await clickByLabel("Results", `document.querySelector('[data-slot="sheet-content"]')`)
    await waitFor(`document.querySelectorAll('#results tbody tr').length > 0`)
    await evalJs(`document.querySelector('#results tbody tr')?.click()`)
    await waitFor(`document.querySelector('[data-slot="sheet-content"]')`)
    await sleep(400)
    const mobileWidth = await evalJs(`document.querySelector('[data-slot="sheet-content"]').getBoundingClientRect().width`)
    if (Math.abs(mobileWidth - 390) > 1) throw new Error(`mobile drawer is not full width: ${mobileWidth}px`)
    await shot("13-mobile-drawer")

    await send("Input.dispatchKeyEvent", { type: "keyDown", key: "Escape", code: "Escape", windowsVirtualKeyCode: 27 }, S)
    await send("Input.dispatchKeyEvent", { type: "keyUp", key: "Escape", code: "Escape", windowsVirtualKeyCode: 27 }, S)
    await sleep(400)
    await evalJs(`window.scrollTo(0, 1400)`)
    await sleep(450)
    const hit = await evalJs(`(() => {
      const el = document.querySelector('#filter-keyword');
      const r = el.getBoundingClientRect();
      const cx = r.left + r.width / 2, cy = r.top + r.height / 2;
      const topEl = document.elementFromPoint(cx, cy);
      return { top: r.top, bottom: r.bottom, viewportH: window.innerHeight, hitId: topEl?.id || topEl?.tagName, isSearch: topEl === el };
    })()`)
    console.log("  mobile scrolled search hit-test:", JSON.stringify(hit))
    if (!hit.isSearch || hit.top < 50 || hit.bottom > hit.viewportH) {
      throw new Error(`mobile sticky filter occluded after scroll: ${JSON.stringify(hit)}`)
    }
    await shot("14-mobile-scrolled-filter")
  }

  const requests = events.filter((e) => e.method === "Network.requestWillBeSent").map((e) => e.params.request.url)
  const external = requests.filter((u) => /^https?:\/\//i.test(u))
  const errors = events.filter(
    (e) => e.method === "Runtime.exceptionThrown" || (e.method === "Runtime.consoleAPICalled" && e.params.type === "error"),
  )
  if (external.length > 0) throw new Error(`external network requests under file://: ${external.join(", ")}`)
  if (errors.length > 0) throw new Error(`browser console/page errors: ${JSON.stringify(errors.map((e) => e.params))}`)
  console.log(`e2e-smoke: OK (${requests.length} requests, 0 external, 0 console errors)`)
  ws.close()
} finally {
  chrome.kill("SIGKILL")
  fs.rmSync(profile, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 })
}
