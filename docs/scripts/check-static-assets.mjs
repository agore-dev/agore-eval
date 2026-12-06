#!/usr/bin/env node
// Detect Git LFS pointer files in the static export. Cloudflare Pages checks
// out the repository without hydrating LFS objects, so `out/` can otherwise
// ship 130-byte pointer files in place of GIF/PNG assets without failing.
import { open, readdir, stat } from 'node:fs/promises';
import path from 'node:path';
import process from 'node:process';

const outDir = path.resolve(process.argv[2] ?? 'out');
const strict = /^(1|true|yes)$/i.test(process.env.STATIC_EXPORT_STRICT ?? '');
const POINTER_PREFIX = 'version https://git-lfs.github.com/spec/v1';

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

let entries;
try {
  entries = await stat(outDir);
} catch {
  console.error(`[static-assets] ${path.relative(process.cwd(), outDir)} does not exist; did the build run?`);
  process.exit(1);
}
if (!entries.isDirectory()) {
  console.error(`[static-assets] ${outDir} is not a directory`);
  process.exit(1);
}

const pointers = [];
for (const file of await walk(outDir)) {
  const handle = await open(file, 'r');
  try {
    const buffer = Buffer.alloc(200);
    const { bytesRead } = await handle.read(buffer, 0, buffer.length, 0);
    if (buffer.subarray(0, bytesRead).toString('utf8').startsWith(POINTER_PREFIX)) {
      pointers.push(file);
    }
  } finally {
    await handle.close();
  }
}

if (pointers.length === 0) {
  console.log('[static-assets] no Git LFS pointer files found in out/');
  process.exit(0);
}

console.error(
  `[static-assets] ${strict ? 'ERROR' : 'WARNING'}: ${pointers.length} Git LFS pointer file(s) found in out/`,
);
for (const file of pointers) console.error(`  - ${path.relative(outDir, file)}`);
console.error(
  '[static-assets] These assets are not real images. Cloudflare Pages does not hydrate Git LFS during builds; ' +
    'run `git lfs pull` before `npm run build` (or enable LFS in the build environment). ' +
    'Set STATIC_EXPORT_STRICT=1 to fail the build instead of warning.',
);

if (strict) process.exit(1);
