/**
 * Postbuild step for the static export (`output: 'export'` in next.config.mjs).
 *
 * The site serves the LLM-friendly markdown of every page at `{page-url}.md`
 * (`/zh/docs/.../page.md`, `/en/docs/.../page.md`). The pre-rendered content
 * route writes those files under `out/llms.mdx/docs/<lang>/<slugs>/content.md`;
 * a static host cannot rewrite `/zh/docs/page.md` to that path, so this script
 * copies each file to the URL the rest of the ecosystem (llms.txt, the
 * Markdown copy button, agents' `{url}.md` convention) already points at.
 *
 * The long `/llms.mdx/docs/.../content.md` paths stay in place: they are the
 * route's native output and may be referenced by older consumers.
 */
import { cp, mkdir, readdir, stat } from 'node:fs/promises';
import path from 'node:path';

const docsDir = path.resolve(import.meta.dirname, '..');
const outDir = path.join(docsDir, 'out');
const contentRoot = path.join(outDir, 'llms.mdx', 'docs');
const sitePagesDir = path.join(docsDir, 'content', 'site-pages');
const languages = ['en', 'zh'];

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

async function exists(target) {
  try {
    await stat(target);
    return true;
  } catch {
    return false;
  }
}

let copied = 0;
const missingLanguages = [];

for (const lang of languages) {
  const langRoot = path.join(contentRoot, lang);
  if (!(await exists(langRoot))) {
    missingLanguages.push(lang);
    continue;
  }

  for (const file of await walk(langRoot)) {
    if (!file.endsWith(`${path.sep}content.md`)) continue;

    // out/llms.mdx/docs/<lang>/<slugs>/content.md -> /<lang>/docs/<slugs>.md
    const relative = path.relative(langRoot, path.dirname(file));
    const target =
      relative === ''
        ? path.join(outDir, lang, 'docs.md')
        : path.join(outDir, lang, 'docs', `${relative}.md`);

    await mkdir(path.dirname(target), { recursive: true });
    await cp(file, target, { force: true });
    copied += 1;
  }
}

if (missingLanguages.length > 0) {
  console.error(
    `postbuild-markdown: no pre-rendered markdown for ${missingLanguages.join(', ')}; did the content route run?`,
  );
  process.exit(1);
}

if (copied === 0) {
  console.error('postbuild-markdown: copied no markdown files; the content route produced nothing');
  process.exit(1);
}

console.log(`postbuild-markdown: published ${copied} pages at /{lang}/docs/**.md`);

// Landing pages are React, not MDX; their Markdown twins are authored in
// `content/site-pages/` so `{page-url}.md` resolves for every sitemap URL too.
for (const file of ['index.md', 'en.md', 'zh.md']) {
  await cp(path.join(sitePagesDir, file), path.join(outDir, file), { force: true });
}
console.log('postbuild-markdown: copied content/site-pages/*.md -> out/*.md');
