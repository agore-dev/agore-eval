#!/usr/bin/env node
/** Local offline acceptance check for the static documentation export. */
import { readFile, stat } from 'node:fs/promises';
import path from 'node:path';
import process from 'node:process';
import { fileURLToPath } from 'node:url';

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const localIndex = process.argv.indexOf('--local');
const outDir = path.resolve(rootDir, localIndex !== -1 ? process.argv[localIndex + 1] ?? 'out' : 'out');
const failures = [];
const checks = { sitemapUrls: 0, pages: 0, markdown: 0, canonicals: 0, hreflang: 0, internalLinks: 0, llmsLinks: 0 };
const fail = (kind, message) => failures.push({ kind, message });
const exists = async (file) => {
  try { return (await stat(file)).isFile(); } catch { return false; }
};

async function resolveLocal(urlPath) {
  const clean = urlPath.split(/[?#]/)[0];
  let decoded = clean;
  try { decoded = decodeURIComponent(clean); } catch { /* keep raw */ }
  const relative = decoded.replace(/^\//, '');
  const candidates = relative === '' ? ['index.html'] : [relative, `${relative}.html`, `${relative}/index.html`];
  for (const candidate of candidates) {
    if (await exists(path.join(outDir, candidate))) return candidate;
  }
  return null;
}

const redirectRules = [];
try {
  const text = await readFile(path.join(outDir, '_redirects'), 'utf8');
  for (const line of text.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (!trimmed || trimmed.startsWith('#')) continue;
    const [source] = trimmed.split(/\s+/);
    if (source) redirectRules.push(source);
  }
} catch { /* optional */ }
const matchesRedirect = (urlPath) =>
  redirectRules.some((source) => {
    if (source === urlPath) return true;
    if (!source.includes('*')) return false;
    const escaped = source.split('*').map((part) => part.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('.*');
    return new RegExp(`^${escaped}$`).test(urlPath);
  });

const attr = (tag, name) => tag.match(new RegExp(`\\b${name}\\s*=\\s*["']([^"']*)["']`, 'i'))?.[1] ?? null;
const canonicalForm = (url) => url.replace(/\/$/, '');
function inspectHtml(html, pageUrl) {
  const canonicals = [...html.matchAll(/<link[^>]*rel=["']canonical["'][^>]*>/gi)].map((m) => attr(m[0], 'href'));
  const alternates = [...html.matchAll(/<link[^>]*rel=["']alternate["'][^>]*>/gi)]
    .map((m) => ({ hreflang: attr(m[0], 'hreflang') ?? attr(m[0], 'hrefLang'), href: attr(m[0], 'href') }))
    .filter((item) => item.hreflang);
  const links = new Set();
  for (const match of html.matchAll(/(?<![\w-])(?:href|src)\s*=\s*"([^"]+)"/gi)) {
    const value = match[1].trim();
    if (!value || /^(#|mailto:|tel:|javascript:|data:)/i.test(value) || value.startsWith('/cdn-cgi/')) continue;
    let resolved;
    try { resolved = new URL(value, pageUrl); } catch { continue; }
    if (resolved.origin !== new URL(pageUrl).origin) continue;
    links.add(resolved.pathname + resolved.search);
  }
  return { canonicals, alternates, links };
}

const sitemapXml = await readFile(path.join(outDir, 'sitemap.xml'), 'utf8').catch(() => '');
const sitemapUrls = [...sitemapXml.matchAll(/<loc>\s*([^<]+?)\s*<\/loc>/g)].map((m) => m[1].replace(/&amp;/g, '&'));
if (sitemapUrls.length === 0) {
  console.error('verify-site: sitemap.xml is missing or lists no URLs');
  process.exit(1);
}
const siteOrigin = new URL(sitemapUrls[0]).origin;
checks.sitemapUrls = sitemapUrls.length;
const canonicalOwners = new Map();
const internalLinks = new Set();

for (const url of sitemapUrls) {
  const parsed = new URL(url);
  if (parsed.origin !== siteOrigin) fail('page', `${url}: off-origin sitemap URL`);
  const file = await resolveLocal(parsed.pathname);
  if (!file) { fail('page', `${url} -> 404`); continue; }
  checks.pages += 1;
  const { canonicals, alternates, links } = inspectHtml(await readFile(path.join(outDir, file), 'utf8'), url);
  if (canonicals.length !== 1) fail('canonical', `${url} has ${canonicals.length} canonical links`);
  else {
    let canonical = null;
    try { canonical = new URL(canonicals[0], url).toString(); } catch { /* reported */ }
    if (!canonical || new URL(canonical).origin !== siteOrigin) fail('canonical', `${url} canonical invalid/off-site: ${canonicals[0]}`);
    else if (canonicalForm(canonical) !== canonicalForm(url)) fail('canonical', `${url} canonical points elsewhere: ${canonical}`);
    else {
      checks.canonicals += 1;
      const key = canonicalForm(canonical);
      canonicalOwners.set(key, [...(canonicalOwners.get(key) ?? []), url]);
    }
  }
  const byLanguage = new Map();
  for (const alternate of alternates) {
    let href = null;
    try { href = new URL(alternate.href, url).toString(); } catch { /* reported */ }
    if (!href || new URL(href).origin !== siteOrigin) {
      fail('hreflang', `${url} hreflang ${alternate.hreflang} is not same-origin: ${alternate.href}`);
      continue;
    }
    const language = alternate.hreflang.toLowerCase();
    byLanguage.set(language, [...(byLanguage.get(language) ?? []), href]);
  }
  let ok = true;
  for (const language of ['en', 'zh', 'x-default']) {
    const count = (byLanguage.get(language) ?? []).length;
    if (count !== 1) { fail('hreflang', `${url} has ${count} ${language} alternates`); ok = false; }
  }
  if (ok) checks.hreflang += 1;
  for (const link of links) internalLinks.add(link);
}

for (const [canonical, owners] of canonicalOwners) {
  if (owners.length > 1) fail('canonical', `${owners[0]} and ${owners.slice(1).join(', ')} share a canonical`);
}
for (const url of sitemapUrls) {
  const pagePath = canonicalForm(new URL(url).pathname);
  const mdPath = pagePath === '' ? '/index.md' : `${pagePath}.md`;
  if (await resolveLocal(mdPath)) checks.markdown += 1;
  else fail('markdown', `${url}.md -> 404`);
}
for (const link of internalLinks) {
  checks.internalLinks += 1;
  if (!(await resolveLocal(link)) && !matchesRedirect(link)) fail('link', `${link} -> 404`);
}

const llmsText = await readFile(path.join(outDir, 'llms.txt'), 'utf8').catch((error) => {
  fail('llms', `llms.txt is not readable: ${error.message}`);
  return '';
});
const llmsLinks = [...llmsText.matchAll(/\]\(([^)\s]+)\)/g)].map((m) => m[1]);
checks.llmsLinks = llmsLinks.length;
for (const link of llmsLinks) {
  if (!/^https?:\/\//i.test(link)) { fail('llms', `relative link in llms.txt: ${link}`); continue; }
  const parsed = new URL(link);
  if (parsed.origin !== siteOrigin) continue;
  if (!/\.(md|txt)$/.test(parsed.pathname)) fail('llms', `llms.txt link does not point at Markdown: ${link}`);
  if (!(await resolveLocal(parsed.pathname))) fail('llms', `${link} -> 404`);
}
if (!(await resolveLocal('/llms-full.txt'))) fail('llms', '/llms-full.txt -> 404');
if (!(await resolveLocal('/robots.txt'))) fail('llms', '/robots.txt -> 404');

const counts = failures.reduce((acc, failure) => {
  acc[failure.kind] = (acc[failure.kind] ?? 0) + 1;
  return acc;
}, {});
console.log(`verify-site: local ${path.relative(rootDir, outDir) || '.'}`);
for (const [label, key] of [
  ['sitemap URLs', 'sitemapUrls'],
  ['pages', 'pages'],
  ['.md twins', 'markdown'],
  ['canonicals', 'canonicals'],
  ['hreflang en/zh/x', 'hreflang'],
  ['internal links', 'internalLinks'],
  ['llms.txt links', 'llmsLinks'],
]) console.log(`  ${label.padEnd(18)} ${checks[key]}`);
console.log(
  `  failures           ${failures.length}` +
    (failures.length ? ` (${Object.entries(counts).map(([k, v]) => `${k}: ${v}`).join(', ')})` : ''),
);
for (const failure of failures.slice(0, 50)) console.log(`  FAIL ${failure.kind}: ${failure.message}`);
process.exit(failures.length === 0 ? 0 : 1);
