#!/usr/bin/env node
// Guard against _redirects rules shadowing files served from /docs/.
//
// Cloudflare Pages follows a matching redirect even when the request also
// matches a static asset, so a broad rule such as `/docs/* /zh/docs/:splat`
// turns every image under /docs/ into a 302 to a page that does not exist.
// This check walks the content for `/docs/<file>.<ext>` references, asserts
// that each one exists in public/ and in the exported out/, and asserts that
// no rule in either _redirects file matches it. It also checks every static
// file shipped under public/docs/ so a future asset cannot regress silently.
import { readdir, readFile, stat } from 'node:fs/promises';
import path from 'node:path';
import process from 'node:process';
import { fileURLToPath } from 'node:url';

const docsDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const publicDir = path.join(docsDir, 'public');
const outDir = path.join(docsDir, 'out');
const sourceDirs = ['content', 'app', 'components', 'lib'];
const sourceExtensions = new Set(['.md', '.mdx', '.ts', '.tsx']);
const assetExtensions = new Set(['.png', '.gif', '.svg', '.webp']);
const assetPattern = /\/docs\/[^"'`()<>\s*]+\.(?:png|gif|svg|webp)/gi;

const failures = [];

function fail(message) {
  failures.push(message);
}

async function walk(dir) {
  let entries;
  try {
    entries = await readdir(dir, { withFileTypes: true });
  } catch {
    return [];
  }
  const files = [];
  for (const entry of entries) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) files.push(...(await walk(full)));
    else if (entry.isFile()) files.push(full);
  }
  return files;
}

function escapeRegExp(value) {
  return value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

// Compile a Cloudflare Pages redirect source. `*` is a greedy splat and
// `:name` matches one path segment; both are the only dynamic forms in use.
function compileSource(source) {
  let pattern = '';
  for (let index = 0; index < source.length; index += 1) {
    const char = source[index];
    if (char === '*') {
      pattern += '(.*)';
      continue;
    }
    if (char === ':') {
      let end = index + 1;
      while (end < source.length && /[A-Za-z0-9_]/.test(source[end])) end += 1;
      pattern += '([^/]+)';
      index = end - 1;
      continue;
    }
    pattern += escapeRegExp(char);
  }
  return new RegExp(`^${pattern}$`);
}

async function readRedirects(label, file) {
  let text;
  try {
    text = await readFile(file, 'utf8');
  } catch {
    fail(`${label} is missing (${path.relative(docsDir, file)})`);
    return null;
  }

  const rules = [];
  text.split(/\r?\n/).forEach((line, index) => {
    const trimmed = line.trim();
    if (!trimmed || trimmed.startsWith('#')) return;
    const [source, destination, code] = trimmed.split(/\s+/);
    if (!source || !destination) return;
    rules.push({
      label,
      line: index + 1,
      source,
      destination,
      code: code ?? '302',
      matcher: compileSource(source),
    });
  });
  return { label, file, text, rules };
}

function matchingRules(rules, assetPath) {
  return rules.filter((rule) => rule.matcher.test(assetPath));
}

function formatRule(rule) {
  return `${rule.label}:${rule.line}  ${rule.source} -> ${rule.destination} ${rule.code}`;
}

const redirects = [];
for (const file of [
  path.join(publicDir, '_redirects'),
  path.join(outDir, '_redirects'),
]) {
  const parsed = await readRedirects(path.relative(docsDir, file), file);
  if (parsed) redirects.push(parsed);
}
if (redirects.length === 2 && redirects[0].text !== redirects[1].text) {
  fail('public/_redirects and out/_redirects differ; rebuild the static export');
}

const redirectRules = redirects.flatMap((entry) => entry.rules);

// 1. Collect /docs/ asset references from the documentation sources.
const references = new Map();
let scannedFiles = 0;
for (const dir of sourceDirs) {
  for (const file of await walk(path.join(docsDir, dir))) {
    if (!sourceExtensions.has(path.extname(file))) continue;
    scannedFiles += 1;
    const lines = (await readFile(file, 'utf8')).split(/\r?\n/);
    lines.forEach((line, index) => {
      for (const match of line.matchAll(assetPattern)) {
        const reference = match[0].split(/[?#]/)[0];
        const occurrences = references.get(reference) ?? [];
        occurrences.push(`${path.relative(docsDir, file)}:${index + 1}`);
        references.set(reference, occurrences);
      }
    });
  }
}

// 2. Every file shipped under public/docs/ is also subject to _redirects.
const publicAssets = new Set();
for (const file of await walk(path.join(publicDir, 'docs'))) {
  if (!assetExtensions.has(path.extname(file).toLowerCase())) continue;
  publicAssets.add(`/${path.relative(publicDir, file).split(path.sep).join('/')}`);
}

const assets = new Set([...references.keys(), ...publicAssets]);
if (assets.size === 0) fail('no /docs/ static assets were found to check');

const rows = [];
for (const assetPath of [...assets].sort()) {
  const relative = assetPath.replace(/^\//, '');
  const inPublic = path.join(publicDir, relative);
  const inOut = path.join(outDir, relative);
  const row = { assetPath, occurrences: references.get(assetPath) ?? [], problems: [] };

  for (const [label, file] of [
    ['public', inPublic],
    ['out', inOut],
  ]) {
    try {
      const info = await stat(file);
      if (!info.isFile()) row.problems.push(`${label} entry is not a file`);
      else if (info.size === 0) row.problems.push(`${label} entry is empty`);
    } catch {
      row.problems.push(`missing in ${label}/`);
    }
  }

  const matched = matchingRules(redirectRules, assetPath);
  for (const rule of matched) row.problems.push(`matched by redirect ${formatRule(rule)}`);

  for (const problem of row.problems) fail(`${assetPath}: ${problem}`);
  rows.push(row);
}

console.log(
  `[doc-assets] scanned ${scannedFiles} source file(s); ${references.size} referenced asset(s), ` +
    `${publicAssets.size} file(s) under public/docs; ${redirectRules.length} redirect rule(s)`,
);
for (const row of rows) {
  const sources = row.occurrences.length > 0 ? ` <- ${row.occurrences.join(', ')}` : '';
  console.log(`  ${row.problems.length === 0 ? 'ok  ' : 'FAIL'} ${row.assetPath}${sources}`);
}

if (failures.length > 0) {
  console.error(`[doc-assets] ERROR: ${failures.length} problem(s) found`);
  for (const failure of failures) console.error(`  - ${failure}`);
  process.exit(1);
}

console.log(
  `[doc-assets] OK: every referenced /docs/ asset exists in public/ and out/ and is not shadowed by _redirects`,
);
