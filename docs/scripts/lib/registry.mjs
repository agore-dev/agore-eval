import { createHash } from 'node:crypto';
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';

/** Shared helpers for the registry install/check scripts. */

export function parseArgs(argv) {
  const args = { _: [] };
  for (let index = 0; index < argv.length; index += 1) {
    const value = argv[index];
    if (!value.startsWith('--')) {
      args._.push(value);
      continue;
    }
    const [key, inline] = value.slice(2).split('=');
    if (inline !== undefined) {
      args[key] = inline;
    } else if (argv[index + 1] && !argv[index + 1].startsWith('--')) {
      args[key] = argv[index + 1];
      index += 1;
    } else {
      args[key] = true;
    }
  }
  return args;
}

export function readJson(path) {
  return JSON.parse(readFileSync(path, 'utf8'));
}

export function sha256(value) {
  return createHash('sha256').update(value, 'utf8').digest('hex');
}

export function shortHash(value) {
  return value ? value.slice(0, 12) : '(none)';
}

export function normalizeLock(lock, lockPath) {
  const base = (lock.registry ?? lock.origin ?? 'https://agore.dev/r/v2').replace(/\/$/, '');
  const origin = lock.origin ?? new URL(base).origin;
  const rawItems = Array.isArray(lock.items)
    ? lock.items
    : Object.entries(lock.items ?? {}).map(([name, value]) => ({ name, ...value }));

  const items = rawItems.map((item, index) => {
    const url = item.url
      ? new URL(item.url, `${base}/`).toString()
      : new URL(`${item.name}.json`, `${base}/`).toString();
    return {
      name: item.name ?? `item-${index + 1}`,
      url,
      files: Array.isArray(item.files) ? item.files : [],
      cssVars: Array.isArray(item.cssVars) ? item.cssVars : [],
      itemSha256: item.sha256 ?? item.itemSha256,
      raw: item,
    };
  });

  return { lock, lockPath, base, origin, items };
}

export async function fetchText(url, { retries = 2 } = {}) {
  let lastError;
  for (let attempt = 0; attempt <= retries; attempt += 1) {
    try {
      const response = await fetch(url, {
        headers: { 'User-Agent': 'agore-registry-cli/2' },
        signal: AbortSignal.timeout(20_000),
        redirect: 'follow',
      });
      if (!response.ok) {
        throw new Error(`HTTP ${response.status} ${response.statusText}`);
      }
      return await response.text();
    } catch (error) {
      lastError = error;
      if (attempt < retries) await new Promise((done) => setTimeout(done, 400 * (attempt + 1)));
    }
  }
  throw new Error(`${url}: ${lastError?.message ?? lastError}`);
}

export async function fetchItem(item) {
  const text = await fetchText(item.url);
  let json;
  try {
    json = JSON.parse(text);
  } catch (error) {
    throw new Error(`${item.url}: invalid JSON (${error.message})`);
  }
  return { text, json };
}

const TYPE_DIRS = {
  'registry:ui': 'components/ui',
  'registry:component': 'components',
  'registry:lib': 'lib',
  'registry:hook': 'hooks',
};

function basename(path) {
  return path.split('/').pop();
}

/**
 * Map one published file to its consumer path.
 *
 * Consumer variant: v2 items carry an explicit `target`, which wins over the
 * lock entry. The hub self-lock variant (agore.dev) resolves the lock path
 * first; keep the two variants in sync otherwise.
 */
export function targetFor(itemFile, itemType, lockEntry, index) {
  if (itemFile.target) return itemFile.target;

  const lockFile =
    lockEntry.files[index] ??
    lockEntry.files.find((candidate) => candidate.path?.endsWith(`/${basename(itemFile.path)}`));
  if (lockFile?.path) return lockFile.path;

  const directory = TYPE_DIRS[itemType];
  if (directory) return `${directory}/${basename(itemFile.path)}`;
  return null;
}

export function writeFile(root, relativePath, content) {
  const absolute = resolve(root, relativePath);
  mkdirSync(dirname(absolute), { recursive: true });
  writeFileSync(absolute, content);
  return absolute;
}

export function localHash(root, relativePath) {
  const absolute = resolve(root, relativePath);
  if (!existsSync(absolute)) return null;
  return sha256(readFileSync(absolute, 'utf8'));
}
