#!/usr/bin/env node
/**
 * Site acceptance check for the static documentation export.
 *
 * Three modes, chosen by the flags:
 *
 *   node scripts/verify-site.mjs                 # local full check (default)
 *   node scripts/verify-site.mjs --local out     # local full check, other dir
 *   node scripts/verify-site.mjs --base https://skill.agore.dev
 *                                                # live sample (deploy gate)
 *   node scripts/verify-site.mjs --base ... --full
 *                                                # full live crawl (health only)
 *
 * Local full check (no network, the merge gate)
 *
 * 1. every URL in `out/sitemap.xml` resolves to an exported page;
 * 2. every page also has its Markdown twin at `{page-url}.md` (`/index.md`
 *    for `/`);
 * 3. every page has exactly one absolute `rel="canonical"` pointing at
 *    itself, and no two pages claim the same canonical URL;
 * 4. every page declares the three hreflang alternates (`en`, `zh`,
 *    `x-default`) as absolute same-origin URLs;
 * 5. no internal `href`/`src` is broken, including links in `llms.txt` which
 *    must be absolute and point at `.md`/`.txt`.
 *
 * Live sample (deploy gate)
 *
 * Fifteen fixed URLs per site: both landing pages, the docs roots, the
 * deepest page, its `.md` twin and OG image, a second deep page, `llms.txt`,
 * `llms-full.txt`, `sitemap.xml` and `robots.txt`. Two requests at a time, an
 * 8s timeout and one retry, so a deploy check stays short and does not look
 * like a crawl from a single IP.
 *
 * Live full crawl (health only, never a deploy gate)
 *
 * Every sitemap URL, `.md` and internal link, at concurrency 2 with an
 * explicit `agore-health/1.0` User-Agent and one retry. The hub's weekly
 * health workflow runs it; feature branches and deploys do not.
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
const outDir = path.resolve(rootDir, arg('local', 'out'));
const local = base === '';
const full = process.argv.includes('--full');
const origin = local ? null : base.replace(/\/$/, '');

// Deploy gate: a deployment must never be a crawl.
const CONCURRENCY = local ? 8 : 2;
const TIMEOUT_MS = local ? 0 : full ? 15_000 : 8_000;
const RETRIES = local ? 0 : full ? 1 : 1;
const USER_AGENT = 'agore-health/1.0 (+https://agore.dev)';

const failures = [];
const checks = {
  sitemapUrls: 0,
  pages: 0,
  markdown: 0,
  canonicals: 0,
  hreflang: 0,
  internalLinks: 0,
  llmsLinks: 0,
  redirectStubs: 0,
  sample: 0,
};

function fail(kind, message) {
  failures.push({ kind, message });
}

async function exists(file) {
  try {
    return (await stat(file)).isFile();
  } catch {
    return false;
  }
}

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

// ---------------------------------------------------------------------------
// Network (live modes only)
// ---------------------------------------------------------------------------

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function request(url, { redirect = 'follow' } = {}) {
  let lastError;
  for (let attempt = 0; attempt <= RETRIES; attempt += 1) {
    try {
      return await fetch(url, {
        redirect,
        headers: { 'User-Agent': USER_AGENT, Accept: '*/*' },
        signal: AbortSignal.timeout(TIMEOUT_MS),
      });
    } catch (error) {
      lastError = error;
      if (attempt < RETRIES) await sleep(500);
    }
  }
  throw lastError;
}

/** HTTP status for a path, or 0 when the host is unreachable. */
async function statusOf(urlPath) {
  if (local) {
    const file = await resolveLocalFile(urlPath);
    if (file) return 200;
    return matchesRedirect(urlPath) ? 302 : 404;
  }
  try {
    return (await request(`${origin}${urlPath}`, { redirect: 'manual' })).status;
  } catch {
    return 0;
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
  const canonicals = [...html.matchAll(/<link[^>]*rel=["']canonical["'][^>]*>/gi)].map(
    (match) => attr(match[0], 'href'),
  );
  const alternates = [...html.matchAll(/<link[^>]*rel=["']alternate["'][^>]*>/gi)]
    .map((match) => ({
      hreflang: attr(match[0], 'hreflang') ?? attr(match[0], 'hrefLang'),
      href: attr(match[0], 'href'),
    }))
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
// Local full check
// ---------------------------------------------------------------------------

async function runLocal() {
  let sitemapXml;
  try {
    sitemapXml = await readFile(path.join(outDir, 'sitemap.xml'), 'utf8');
  } catch {
    console.error(`verify-site: ${outDir}/sitemap.xml does not exist; did the build run?`);
    process.exit(1);
  }

  const sitemapUrls = [...sitemapXml.matchAll(/<loc>([^<]+)<\/loc>/g)].map((match) => match[1]);
  if (sitemapUrls.length === 0) {
    console.error('verify-site: sitemap.xml lists no URLs');
    process.exit(1);
  }

  const siteOrigin = new URL(sitemapUrls[0]).origin;
  checks.sitemapUrls = sitemapUrls.length;
  await loadRedirects();

  const canonicalOwners = new Map();
  const internalLinks = new Set();

  function checkPage(url, html) {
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
        if ((byLanguage.get(language) ?? []).length !== 1) {
          fail('hreflang', `${url} has ${(byLanguage.get(language) ?? []).length} ${language} alternates`);
        }
      }
      if (['en', 'zh', 'x-default'].every((language) => (byLanguage.get(language) ?? []).length === 1)) {
        checks.hreflang += 1;
      }
    }

    for (const link of links) internalLinks.add(link);
  }

  await mapLimit(sitemapUrls, CONCURRENCY, async (url) => {
    const parsed = new URL(url);
    const file = await resolveLocalFile(parsed.pathname);
    if (!file) {
      fail('page', `${url} -> 404`);
      return;
    }
    checks.pages += 1;
    checkPage(url, await readFile(path.join(outDir, file), 'utf8'));
  });

  // Every page has a Markdown twin. `/` is published as `/index.md`.
  await mapLimit(sitemapUrls, CONCURRENCY, async (url) => {
    const target = new URL(url);
    const pagePath = canonicalForm(target.pathname);
    const mdPath = pagePath === '' ? '/index.md' : `${pagePath}.md`;
    if (await resolveLocalFile(mdPath)) checks.markdown += 1;
    else fail('markdown', `${url}.md -> 404`);
  });

  for (const [, owners] of canonicalOwners) {
    if (owners.length > 1) {
      fail('canonical', `${owners[0]} and ${owners.slice(1).join(', ')} share a canonical`);
    }
  }

  await mapLimit([...internalLinks], CONCURRENCY, async (link) => {
    checks.internalLinks += 1;
    if (!(await resolveLocalFile(link)) && !matchesRedirect(link)) {
      fail('link', `${link} -> 404`);
    }
  });

  let llmsText = '';
  try {
    llmsText = await readFile(path.join(outDir, 'llms.txt'), 'utf8');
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
    if (!(await resolveLocalFile(parsed.pathname))) {
      fail('llms', `${link} -> 404`);
    }
  }
  if (!(await resolveLocalFile('/llms-full.txt'))) fail('llms', '/llms-full.txt -> 404');
  if (!(await resolveLocalFile('/robots.txt'))) fail('llms', '/robots.txt -> 404');
}

// ---------------------------------------------------------------------------
// Live sample / full
// ---------------------------------------------------------------------------

function deepestPages(sitemapUrls, count) {
  return [...sitemapUrls]
    .sort((a, b) => new URL(b).pathname.split('/').length - new URL(a).pathname.split('/').length)
    .slice(0, count);
}

function ogPath(originUrl) {
  // /en/docs/a/b -> /og/docs/en/a/b/image.png; /zh/docs -> /og/docs/zh/image.png
  const match = new URL(originUrl).pathname.match(/^\/(en|zh)\/docs(.*)$/);
  if (!match) return '';
  const [, lang, rest] = match;
  return `/og/docs/${lang}${rest.replace(/\/$/, '')}/image.png`;
}

function sampleUrls(sitemapUrls) {
  const originUrl = sitemapUrls[0];
  const deep = deepestPages(sitemapUrls, 3);
  const [first, second] = deep;

  return [
    '/en',
    '/zh',
    '/en/docs',
    '/en/docs/user',
    '/zh/docs/user',
    '/en/docs/contributor',
    '/zh/docs/contributor',
    first ? new URL(first).pathname : '',
    first ? `${canonicalForm(new URL(first).pathname)}.md` : '',
    first ? ogPath(first) : '',
    second ? new URL(second).pathname : '',
    '/llms.txt',
    '/llms-full.txt',
    '/sitemap.xml',
    '/robots.txt',
  ].filter(Boolean);
}

async function runLiveSample() {
  let sitemapXml;
  try {
    const response = await request(`${origin}/sitemap.xml`);
    if (!response.ok) throw new Error(`${response.status}`);
    sitemapXml = await response.text();
  } catch (error) {
    console.error(`verify-site: cannot read ${origin}/sitemap.xml: ${error.message}`);
    process.exit(1);
  }

  const sitemapUrls = [...sitemapXml.matchAll(/<loc>([^<]+)<\/loc>/g)].map((match) => match[1]);
  checks.sitemapUrls = sitemapUrls.length;
  const urls = [...new Set(sampleUrls(sitemapUrls))];
  for (const urlPath of urls) {
    try {
      const response = await request(`${origin}${urlPath}`);
      checks.sample += 1;
      if (response.status !== 200) {
        fail('sample', `${urlPath} -> ${response.status}`);
        continue;
      }

      const type = response.headers.get('content-type') ?? '';
      if (type.includes('text/html')) {
        const html = await response.text();
        const { isRefresh, canonicals, alternates } = inspectHtml(html, `${origin}${urlPath}`);
        if (isRefresh) {
          checks.redirectStubs += 1;
        } else {
          if (canonicals.length !== 1) {
            fail('sample', `${urlPath} has ${canonicals.length} canonical links`);
          }
          const languages = new Set(
            alternates.map((alternate) => alternate.hreflang?.toLowerCase()),
          );
          for (const language of ['en', 'zh', 'x-default']) {
            if (!languages.has(language)) fail('sample', `${urlPath} lacks ${language} hreflang`);
          }
        }
      } else if (urlPath.endsWith('.md')) {
        const body = await response.text();
        if (body.trim().length === 0) fail('sample', `${urlPath} is empty`);
      }
    } catch (error) {
      fail('sample', `${urlPath} -> ${error.message}`);
    }
  }
}

async function runLiveFull() {
  let sitemapXml;
  try {
    const response = await request(`${origin}/sitemap.xml`);
    if (!response.ok) throw new Error(`${response.status}`);
    sitemapXml = await response.text();
  } catch (error) {
    console.error(`verify-site: cannot read ${origin}/sitemap.xml: ${error.message}`);
    process.exit(1);
  }

  const sitemapUrls = [...sitemapXml.matchAll(/<loc>([^<]+)<\/loc>/g)].map((match) => match[1]);
  checks.sitemapUrls = sitemapUrls.length;
  const siteOrigin = new URL(sitemapUrls[0]).origin;
  const canonicalOwners = new Map();
  const internalLinks = new Set();

  function checkPage(url, html) {
    const { isRefresh, canonicals, alternates, links } = inspectHtml(html, url);
    if (isRefresh) {
      checks.redirectStubs += 1;
    } else {
      if (canonicals.length !== 1) {
        fail('canonical', `${url} has ${canonicals.length} canonical links`);
      } else {
        const canonical = normalizeUrl(canonicals[0], url);
        if (!canonical || canonicalForm(canonical) !== canonicalForm(url)) {
          fail('canonical', `${url} canonical points elsewhere: ${canonical}`);
        } else {
          checks.canonicals += 1;
          const key = canonicalForm(canonical);
          const owners = canonicalOwners.get(key) ?? [];
          owners.push(url);
          canonicalOwners.set(key, owners);
        }
      }
      const languages = new Set(
        alternates.map((alternate) => alternate.hreflang?.toLowerCase()),
      );
      for (const language of ['en', 'zh', 'x-default']) {
        if (!languages.has(language)) fail('hreflang', `${url} lacks ${language} hreflang`);
      }
      if (['en', 'zh', 'x-default'].every((language) => languages.has(language))) {
        checks.hreflang += 1;
      }
    }
    for (const link of links) internalLinks.add(link);
  }

  const pages = await mapLimit(sitemapUrls, CONCURRENCY, async (url) => {
    try {
      const response = await request(`${origin}${new URL(url).pathname}`, { redirect: 'manual' });
      if (response.status !== 200) {
        fail('page', `${url} -> ${response.status}`);
        return null;
      }
      return { url, html: await response.text() };
    } catch (error) {
      fail('page', `${url} -> ${error.message}`);
      return null;
    }
  });

  for (const page of pages) {
    if (!page) continue;
    checks.pages += 1;
    checkPage(page.url, page.html);
  }

  await mapLimit(sitemapUrls, CONCURRENCY, async (url) => {
    const pagePath = canonicalForm(new URL(url).pathname);
    const mdPath = pagePath === '' ? '/index.md' : `${pagePath}.md`;
    const status = await statusOf(mdPath);
    if (status !== 200) fail('markdown', `${url}.md -> ${status}`);
    else checks.markdown += 1;
  });

  for (const [, owners] of canonicalOwners) {
    if (owners.length > 1) {
      fail('canonical', `${owners[0]} and ${owners.slice(1).join(', ')} share a canonical`);
    }
  }

  await mapLimit([...internalLinks], CONCURRENCY, async (link) => {
    checks.internalLinks += 1;
    const status = await statusOf(link);
    if (status !== 200 && status !== 302) fail('link', `${link} -> ${status}`);
  });

  try {
    const response = await request(`${origin}/llms.txt`);
    const text = await response.text();
    const llmsLinks = [...text.matchAll(/\]\(([^)\s]+)\)/g)].map((match) => match[1]);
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
  } catch (error) {
    fail('llms', `llms.txt is not readable: ${error.message}`);
  }
}

// ---------------------------------------------------------------------------
// Main
// ---------------------------------------------------------------------------

if (local) {
  await runLocal();
} else if (full) {
  await runLiveFull();
} else {
  await runLiveSample();
}

const counts = failures.reduce((accumulator, failure) => {
  accumulator[failure.kind] = (accumulator[failure.kind] ?? 0) + 1;
  return accumulator;
}, {});

const mode = local ? `local ${path.relative(rootDir, outDir) || '.'}` : full ? 'live full' : 'live sample';
console.log(`verify-site: ${mode}${local ? '' : ` (${origin})`}`);
console.log(`  sitemap URLs      ${checks.sitemapUrls}`);
console.log(`  pages 200         ${checks.pages}`);
console.log(`  .md twins 200     ${checks.markdown}`);
console.log(`  canonical unique  ${checks.canonicals}`);
console.log(`  hreflang en/zh/x  ${checks.hreflang}`);
console.log(`  internal links    ${checks.internalLinks}`);
console.log(`  llms.txt links    ${checks.llmsLinks}`);
console.log(`  redirect stubs    ${checks.redirectStubs}`);
if (!local && !full) console.log(`  sampled URLs      ${checks.sample}`);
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
