/**
 * Postbuild step for the static export:
 * 1. publish landing-page and feature-page Markdown twins from content/site-pages/;
 * 2. copy out/llms.mdx/<lang>/** to out/<lang>/** so {page-url}.md resolves;
 * 3. fail (or warn) on Git LFS pointer files and on _redirects shadowing assets.
 */
import { cp, mkdir, open, readdir, readFile, stat } from 'node:fs/promises';
import path from 'node:path';

const root = path.resolve(import.meta.dirname, '..');
const outDir = path.join(root, 'out');
const sitePagesDir = path.join(root, 'content', 'site-pages');
const strict = /^(1|true|yes)$/i.test(process.env.STATIC_EXPORT_STRICT ?? '');

for (const file of ['index.md', 'en.md', 'zh.md']) {
  await cp(path.join(sitePagesDir, file), path.join(outDir, file), { force: true });
}

// Feature pages are React routes, not docs-source pages; publish their
// Markdown twins so every sitemap URL keeps a fetchable `.md` mirror.
for (const page of ['evaluate', 'recording', 'quickstart']) {
  for (const lang of ['en', 'zh']) {
    await mkdir(path.join(outDir, lang), { recursive: true });
    await cp(
      path.join(sitePagesDir, `${page}.${lang}.md`),
      path.join(outDir, lang, `${page}.md`),
      { force: true },
    );
  }
}

for (const lang of ['en', 'zh']) {
  await cp(path.join(outDir, 'llms.mdx', lang), path.join(outDir, lang), {
    recursive: true,
    force: true,
  });
}

async function walk(dir) {
  const entries = await readdir(dir, { withFileTypes: true });
  const files = [];
  for (const entry of entries) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) files.push(...(await walk(full)));
    else if (entry.isFile()) files.push(full);
  }
  return files;
}

const files = await walk(outDir);
const pointers = [];
for (const file of files) {
  const handle = await open(file, 'r');
  try {
    const buffer = Buffer.alloc(120);
    const { bytesRead } = await handle.read(buffer, 0, buffer.length, 0);
    if (buffer.subarray(0, bytesRead).toString('utf8').startsWith('version https://git-lfs.github.com/spec/v1')) {
      pointers.push(path.relative(outDir, file));
    }
  } finally {
    await handle.close();
  }
}
if (pointers.length > 0) {
  const message = `[postbuild] ${pointers.length} Git LFS pointer file(s) in out/: ${pointers.join(', ')}`;
  if (strict) throw new Error(message);
  console.warn(`${message} (run git lfs pull)`);
}

const redirectRules = (await readFile(path.join(outDir, '_redirects'), 'utf8'))
  .split(/\r?\n/)
  .map((line) => line.trim())
  .filter((line) => line && !line.startsWith('#'))
  .map((line) => line.split(/\s+/)[0]);
const matchesRule = (rule, value) =>
  new RegExp(`^${rule.replace(/[.+?^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '.*')}$`).test(value);
const assets = files
  .map((file) => `/${path.relative(outDir, file).split(path.sep).join('/')}`)
  .filter((file) => file.startsWith('/docs/') && /\.(png|gif|svg|webp)$/i.test(file));
const shadowed = assets.filter((asset) => redirectRules.some((rule) => matchesRule(rule, asset)));
if (shadowed.length > 0) {
  throw new Error(`[postbuild] _redirects shadows exported assets: ${shadowed.join(', ')}`);
}
console.log(`[postbuild] ok: ${assets.length} docs assets checked, ${pointers.length} LFS pointer(s)`);
