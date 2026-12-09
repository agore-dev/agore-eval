#!/usr/bin/env node
/**
 * Full-site acceptance check for a static documentation export.
 *
 * Runs against the build output (`out/`) by default, or against the deployed
 * origin with `--base https://skill.agore.dev`. It is exhaustive, not a
 * sample: every URL in `sitemap.xml` is visited, and every internal link on
 * every exported page is resolved.
 *
 * What it asserts
 *
 * 1. every sitemap URL serves a page (200);
 * 2. every page also serves its Markdown twin at `{page-url}.md` (200);
 * 3. every page has exactly one absolute `rel="canonical"` that points at
 *    itself, and no two pages claim the same canonical URL;
 * 4. every page declares the three hreflang alternates (`en`, `zh`,
 *    `x-default`) as absolute same-origin URLs;
 * 5. no internal `href`/`src` is broken: every same-origin link resolves to a
 *    file in the export (or to a `_redirects` rule the host applies).
 *
 * Redirect stubs (the `/zh/docs` entry and the evaluator's `/`) carry a
 * `http-equiv="refresh"` instead of Next metadata; they are checked for being
 * served, but exempt from 3 and 4 because they are not indexable pages.
 *
 * Usage:
 *
 *   node scripts/verify-site.mjs                 # check ./out
 *   node scripts/verify-site.mjs --base https://skill.agore.dev
 *   node scripts/verify-site.mjs --out dist
 */
import { readFile, stat } from 'node:fs/promises';
import path from 'node:path';
import process from 'node:process';
import { fileURLToPath } from 'node:url';

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const rootDir = path.resolve(scriptDir, '..');

function arg(name, fallback) {
  const index = process.argv.indexOf(`--${name}`);
  if (index === -1) return fallback;
  return process.argv[index + 1] ?? fallback;
}

const base = arg('base', '');
const outDir = path.resolve(rootDir, arg('out', 'out'));
const CONCURRENCY = Number(arg('concurrency', '10'));
const local = base === '';
const origin = local ? null : base.replace(/\/$/, '');

const failures = [];
const checks = {
  sitemapUrls: 0,
  pages: 0,
  markdown: 0,
  canonicals: 0,
  hreflang: 0,
  internalLinks: 0,
  redirectStubs: 0,
  llmsLinks: 0,
};

function fail(kind, message) {
  failures.push({ kind, message });
}

/** Run `worker` over `items` with a fixed number of in-flight tasks. */
async function mapLimit(items, limit, worker) {
  const results = new Array(items.length);
  let next = 0;
  async function runner() {
    while (next < items.length) {
      const index = next;
      next += 1;
      results[index] = await worker(items[index], index);
    }
  }
  await Promise.all(Array.from({ length: Math.min(limit, items.length) }, runner));
  return results;
}

async function exists(file) {
  try {
    const info = await stat(file);
    return info.isFile();
  } catch {
    return false;
  }
}

// ---------------------------------------------------------------------------
// Local export resolution
// ---------------------------------------------------------------------------

const redirectRules = [];

async function loadRedirects() {
  if (!local) return;
  try {
    const text = await readFile(path.join(outDir, '_redirects'), 'utf8');
    for (const line of text.split('\n')) {
      const trimmed = line.trim();
      if (!trimmed || trimmed.startsWith('#')) continue;
      const [source] = trimmed.split(/\s+/);
      if (source) redirectRules.push(source);
    }
  } catch {
    // No `_redirects`: nothing to allow beyond real files.
  }
}

function matchesRedirect(urlPath) {
  return redirectRules.some((source) => {
    if (source === urlPath) return true;
    if (!source.includes('*')) return false;
    const pattern = new RegExp(
      `^${source
        .split('*')
        .map((part) => part.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
        .join('.*')}$`,
    );
    return pattern.test(urlPath);
  });
}

/** Resolve an exported URL path to a file, the way a static host would. */
async function resolveLocalFile(urlPath) {
  const clean = urlPath.split(/[?#]/)[0];
  const relative = clean.replace(/^\//, '');
  const candidates =
    relative === ''
      ? ['index.html']
      : [relative, `${relative}.html`, `${relative}/index.html`];

  for (const candidate of candidates) {
    const file = path.join(outDir, candidate);
    if (await exists(file)) return candidate;
  }
  return null;
}

async function resolveTarget(urlPath) {
  if (local) {
    const file = await resolveLocalFile(urlPath);
    if (file) return { ok: true, file };
    return { ok: matchesRedirect(urlPath), redirect: true };
  }
  try {
    const response = await request(`${origin}${urlPath}`, { redirect: 'manual' });
    return {
      ok: response.status >= 200 && response.status < 400,
      status: response.status,
    };
  } catch {
    return { ok: false, status: 0 };
  }
}

// ---------------------------------------------------------------------------
// Remote helpers
// ---------------------------------------------------------------------------

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

/**
 * Fetch with retries: the deployed check runs over the public internet, where
 * a single connect timeout must not crash the run or count as a 404.
 */
async function request(url, options = {}, attempts = 5) {
  let lastError;
  for (let attempt = 0; attempt < attempts; attempt += 1) {
    try {
      return await fetch(url, { ...options, signal: AbortSignal.timeout(30_000) });
    } catch (error) {
      lastError = error;
      if (attempt < attempts - 1) await sleep(750 * (attempt + 1));
    }
  }
  throw lastError;
}

async function fetchText(url) {
  const response = await request(url, { redirect: 'follow' });
  if (!response.ok) throw new Error(`${response.status} ${response.statusText}`);
  return response.text();
}

async function readPage(urlPath) {
  if (local) {
    const file = await resolveLocalFile(urlPath);
    if (!file) return null;
    return readFile(path.join(outDir, file), 'utf8');
  }
  try {
    return await fetchText(`${origin}${urlPath}`);
  } catch {
    return null;
  }
}

async function statusOf(urlPath) {
  if (local) {
    const file = await resolveLocalFile(urlPath);
    if (file) return 200;
    return matchesRedirect(urlPath) ? 302 : 404;
  }
  try {
    const response = await request(`${origin}${urlPath}`, { redirect: 'manual' });
    return response.status;
  } catch {
    return 0;
  }
}

// ---------------------------------------------------------------------------
// HTML inspection
// ---------------------------------------------------------------------------

function attr(tag, name) {
  const match = tag.match(new RegExp(`${name}\\s*=\\s*"([^"]*)"`, 'i'));
  return match ? match[1] : null;
}

function normalizeUrl(value, pageUrl) {
  if (!value) return null;
  try {
    const resolved = new URL(value, pageUrl);
    resolved.hash = '';
    return resolved.toString();
  } catch {
    return null;
  }
}

function canonicalForm(url) {
  return url.replace(/\/$/, '');
}

function inspectHtml(html, pageUrl) {
  const isRefresh = /http-equiv=["']refresh["']/i.test(html);
  const canonicals = [...html.matchAll(/<link[^>]*rel=["']canonical["'][^>]*>/gi)].map((match) => attr(match[0], 'href'));
  const alternates = [...html.matchAll(/<link[^>]*rel=["']alternate["'][^>]*>/gi)]
    .map((match) => ({ hreflang: attr(match[0], 'hreflang') ?? attr(match[0], 'hrefLang'), href: attr(match[0], 'href') }))
    .filter((item) => item.hreflang);

  const links = new Set();
  for (const match of html.matchAll(/(?<![\w-])(?:href|src)\s*=\s*"([^"]+)"/gi)) {
    const value = match[1].trim();
    if (!value) continue;
    if (/^(#|mailto:|tel:|javascript:|data:)/i.test(value)) continue;
    // Cloudflare rewrites exposed e-mail addresses into /cdn-cgi/l/email-protection
    // links; that path only works through the edge, never as a static file.
    if (value.startsWith('/cdn-cgi/')) continue;
    let resolved;
    try {
      resolved = new URL(value, pageUrl);
    } catch {
      continue;
    }
    if (resolved.origin !== new URL(pageUrl).origin) continue;
    resolved.hash = '';
    links.add(resolved.pathname + resolved.search);
  }

  return { isRefresh, canonicals, alternates, links };
}

// ---------------------------------------------------------------------------
// Main
// ---------------------------------------------------------------------------

let sitemapXml;
try {
  sitemapXml = local
    ? await readFile(path.join(outDir, 'sitemap.xml'), 'utf8')
    : await fetchText(`${origin}/sitemap.xml`);
} catch (error) {
  console.error(`verify-site: cannot read sitemap.xml: ${error.message}`);
  process.exit(1);
}
const sitemapUrls = [...sitemapXml.matchAll(/<loc>([^<]+)<\/loc>/g)].map((match) => match[1]);
const siteOrigin = new URL(sitemapUrls[0]).origin;

await loadRedirects();

if (sitemapUrls.length === 0) {
  console.error('verify-site: sitemap.xml lists no URLs; did the build run?');
  process.exit(1);
}

checks.sitemapUrls = sitemapUrls.length;

// 1. Every sitemap URL is served.
await mapLimit(sitemapUrls, CONCURRENCY, async (url) => {
  const status = await statusOf(new URL(url).pathname);
  if (status !== 200) fail('page', `${url} -> ${status}`);
  else checks.pages += 1;
});

// 2. Every page has a Markdown twin. `/` is published as `/index.md`, the way
// fumadocs writes it for the site index.
await mapLimit(sitemapUrls, CONCURRENCY, async (url) => {
  const target = new URL(url);
  const pagePath = canonicalForm(target.pathname);
  const mdPath = pagePath === '' ? '/index.md' : `${pagePath}.md`;
  const status = await statusOf(mdPath);
  if (status !== 200) fail('markdown', `${url}.md -> ${status}`);
  else checks.markdown += 1;
});

// 3 + 4. Canonical and hreflang per page.
const canonicalOwners = new Map();
const internalLinks = new Set();
await mapLimit(sitemapUrls, CONCURRENCY, async (url) => {
  const parsed = new URL(url);
  const html = await readPage(parsed.pathname);
  if (html === null) {
    fail('page', `${url} has no exported HTML`);
    return;
  }

  const { isRefresh, canonicals, alternates, links } = inspectHtml(html, url);
  if (isRefresh) {
    checks.redirectStubs += 1;
  } else {
    if (canonicals.length !== 1) {
      fail('canonical', `${url} has ${canonicals.length} canonical links`);
    } else {
      const canonical = normalizeUrl(canonicals[0], url);
      if (!canonical) {
        fail('canonical', `${url} canonical is not a URL: ${canonicals[0]}`);
      } else if (new URL(canonical).origin !== siteOrigin) {
        fail('canonical', `${url} canonical points off-site: ${canonical}`);
      } else if (canonicalForm(canonical) !== canonicalForm(url)) {
        fail('canonical', `${url} canonical points elsewhere: ${canonical}`);
      } else {
        checks.canonicals += 1;
        const key = canonicalForm(canonical);
        const owners = canonicalOwners.get(key) ?? [];
        owners.push(url);
        canonicalOwners.set(key, owners);
      }
    }

    const byLanguage = new Map();
    for (const alternate of alternates) {
      const href = normalizeUrl(alternate.href, url);
      if (!href || new URL(href).origin !== siteOrigin) {
        fail('hreflang', `${url} hreflang ${alternate.hreflang} is not a same-origin URL: ${alternate.href}`);
        continue;
      }
      const language = alternate.hreflang.toLowerCase();
      const values = byLanguage.get(language) ?? [];
      values.push(href);
      byLanguage.set(language, values);
    }
    for (const language of ['en', 'zh', 'x-default']) {
      const values = byLanguage.get(language) ?? [];
      if (values.length !== 1) {
        fail('hreflang', `${url} has ${values.length} ${language} alternates`);
      }
    }
    if (['en', 'zh', 'x-default'].every((language) => (byLanguage.get(language) ?? []).length === 1)) {
      checks.hreflang += 1;
    }
  }

  // 5. Collect internal links (checked once, globally, below).
  for (const link of links) internalLinks.add(link);
});

for (const [, owners] of canonicalOwners) {
  if (owners.length > 1) fail('canonical', `${owners[0]} and ${owners.slice(1).join(', ')} share a canonical`);
}

await mapLimit([...internalLinks], CONCURRENCY, async (link) => {
  const target = await resolveTarget(link);
  checks.internalLinks += 1;
  if (!target.ok) fail('link', `${link} -> ${target.status ?? 'missing'}`);
});

// 6. llms.txt: every link is absolute and served, and llms-full.txt exists.
let llmsText = '';
try {
  llmsText = local
    ? await readFile(path.join(outDir, 'llms.txt'), 'utf8')
    : await fetchText(`${origin}/llms.txt`);
} catch (error) {
  fail('llms', `llms.txt is not readable: ${error.message}`);
}

const llmsLinks = [...llmsText.matchAll(/\]\(([^)\s]+)\)/g)].map((match) => match[1]);
checks.llmsLinks = llmsLinks.length;
for (const link of llmsLinks) {
  if (!/^https?:\/\//i.test(link)) {
    fail('llms', `relative link in llms.txt: ${link}`);
    continue;
  }
  const parsed = new URL(link);
  if (parsed.origin !== siteOrigin) continue;
  if (!parsed.pathname.endsWith('.md') && !parsed.pathname.endsWith('.txt')) {
    fail('llms', `llms.txt link does not point at Markdown: ${link}`);
  }
}
await mapLimit(llmsLinks, CONCURRENCY, async (link) => {
  if (!/^https?:\/\//i.test(link)) return;
  const parsed = new URL(link);
  if (parsed.origin !== siteOrigin) return;
  const status = await statusOf(parsed.pathname);
  if (status !== 200) fail('llms', `${link} -> ${status}`);
});
const fullStatus = await statusOf('/llms-full.txt');
if (fullStatus !== 200) fail('llms', `/llms-full.txt -> ${fullStatus}`);

// ---------------------------------------------------------------------------
// Report
// ---------------------------------------------------------------------------

const counts = failures.reduce((accumulator, failure) => {
  accumulator[failure.kind] = (accumulator[failure.kind] ?? 0) + 1;
  return accumulator;
}, {});

console.log(`verify-site: ${local ? 'local export' : origin}`);
console.log(`  sitemap URLs      ${checks.sitemapUrls}`);
console.log(`  pages 200         ${checks.pages}`);
console.log(`  .md twins 200     ${checks.markdown}`);
console.log(`  canonical unique  ${checks.canonicals} (${canonicalOwners.size} distinct)`);
console.log(`  hreflang en/zh/x  ${checks.hreflang}`);
console.log(`  internal links    ${checks.internalLinks}`);
console.log(`  llms.txt links    ${checks.llmsLinks}`);
console.log(`  redirect stubs    ${checks.redirectStubs}`);
console.log(
  `  failures          ${failures.length}` +
    (failures.length > 0
      ? ` (${Object.entries(counts)
          .map(([kind, count]) => `${kind}: ${count}`)
          .join(', ')})`
      : ''),
);

for (const failure of failures.slice(0, 50)) {
  console.log(`  FAIL ${failure.kind}: ${failure.message}`);
}

process.exit(failures.length === 0 ? 0 : 1);
