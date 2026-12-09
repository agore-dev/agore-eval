#!/usr/bin/env node
import { writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import {
  fetchItem,
  fetchText,
  localHash,
  normalizeLock,
  parseArgs,
  readJson,
  sha256,
  shortHash,
  targetFor,
} from './lib/registry.mjs';

/**
 * Registry drift check.
 *
 *   node scripts/registry-check.mjs --lock registry.lock.json --root .
 *
 * For every locked item it compares:
 *
 *   upstream  sha256 of the file content published at the locked URL
 *   lock      sha256 recorded in registry.lock.json
 *   local     sha256 of the installed file on disk
 *
 * Any mismatch prints a human-readable diff and exits 1, so CI can block a
 * release. `--update` rewrites the lock from upstream content after review.
 * No `ui.shadcn.com` request is made.
 */

const args = parseArgs(process.argv.slice(2));
const root = resolve(args.root ?? process.cwd());
const lockPath = resolve(args.lock ?? 'registry.lock.json');
const update = Boolean(args.update);

let lock;
try {
  lock = normalizeLock(readJson(lockPath), lockPath);
} catch (error) {
  console.error(`registry-check: cannot read ${lockPath}: ${error.message}`);
  process.exit(2);
}

const problems = [];
const rows = [];
const updatedItems = [];

for (const item of lock.items) {
  const row = { name: item.name, url: item.url, files: [], notes: [] };

  let published;
  try {
    published = await fetchItem(item);
  } catch (error) {
    problems.push(`${item.name}: ${error.message}`);
    rows.push(row);
    continue;
  }

  if (item.itemSha256) {
    const actualItem = sha256(published.text);
    if (actualItem !== item.itemSha256) {
      row.notes.push(
        `item JSON changed: ${shortHash(item.itemSha256)} -> ${shortHash(actualItem)}`,
      );
      problems.push(`${item.name}: item JSON drift`);
    }
  }

  const publishedFiles = published.json.files ?? [];
  if (publishedFiles.length !== item.files.length) {
    row.notes.push(
      `file count changed: lock ${item.files.length}, published ${publishedFiles.length}`,
    );
    problems.push(`${item.name}: file count drift`);
  }

  const nextFiles = [];
  for (const [index, file] of publishedFiles.entries()) {
    const target = targetFor(file, published.json.type, item, index);
    if (!target) {
      row.notes.push(`cannot map ${file.path}`);
      problems.push(`${item.name}: cannot map ${file.path}`);
      continue;
    }
    const upstream = sha256(file.content ?? '');
    const expected =
      item.files.find((entry) => entry.path === target)?.sha256 ??
      item.files[index]?.sha256 ??
      null;
    const local = localHash(root, target);

    const status = {
      path: target,
      upstream,
      expected,
      local,
      upstreamOk: expected ? upstream === expected : true,
      localOk: local === null ? null : expected ? local === expected : true,
    };
    row.files.push(status);

    if (expected && upstream !== expected) {
      problems.push(`${item.name}: upstream ${target} drifted`);
    }
    if (expected && local !== null && local !== expected) {
      problems.push(`${item.name}: local ${target} modified`);
    }
    if (expected && local === null) {
      row.notes.push(`not installed: ${target}`);
    }

    nextFiles.push({ path: target, sha256: upstream });
  }

  const publishedCssVars = [
    ...Object.values(published.json.cssVars ?? {}).flatMap((group) => Object.keys(group)),
  ];
  if (item.cssVars.length > 0 && publishedCssVars.length > 0) {
    const missing = item.cssVars.filter((token) => !publishedCssVars.includes(token.replace(/^--/, '')));
    const added = publishedCssVars.filter((token) => !item.cssVars.includes(`--${token}`));
    if (missing.length) row.notes.push(`cssVars removed upstream: ${missing.join(', ')}`);
    if (added.length) row.notes.push(`cssVars added upstream: ${added.map((token) => `--${token}`).join(', ')}`);
    if (missing.length || added.length) problems.push(`${item.name}: cssVars drift`);
  }

  if (update) {
    updatedItems.push({
      ...item.raw,
      name: item.name,
      url: item.url,
      files: nextFiles,
      ...(publishedCssVars.length > 0
        ? { cssVars: publishedCssVars.map((token) => `--${token}`) }
        : {}),
    });
  }

  rows.push(row);
}

for (const row of rows) {
  console.log(`\n${row.name}`);
  console.log(`  ${row.url}`);
  if (row.files.length === 0 && row.notes.length === 0) console.log('  (no files)');
  for (const file of row.files) {
    console.log(
      `  ${file.upstreamOk ? 'OK  ' : 'DRIFT'} upstream  ${file.path}  ${shortHash(file.upstream)}`,
    );
    if (file.expected && !file.upstreamOk) {
      console.log(`        lock      ${shortHash(file.expected)}`);
    }
    if (file.local !== null) {
      console.log(
        `  ${file.localOk ? 'OK  ' : 'DRIFT'} local     ${file.path}  ${shortHash(file.local)}`,
      );
    }
  }
  for (const note of row.notes) console.log(`  note: ${note}`);
}

const lockedTokens = lock.lock.tokens;
if (lockedTokens) {
  const url = new URL(lockedTokens.url, `${lock.base}/`).toString();
  console.log('\ntokens');
  console.log(`  ${url}`);
  try {
    const css = await fetchText(url);
    const actual = sha256(css);
    if (lockedTokens.sha256 && lockedTokens.sha256 !== actual) {
      console.log(`  DRIFT upstream  ${shortHash(actual)} (lock ${shortHash(lockedTokens.sha256)})`);
      problems.push(`tokens: ${url} drifted`);
    } else {
      console.log(`  OK    upstream  ${shortHash(actual)}`);
    }
    if (lockedTokens.path) {
      const local = localHash(root, lockedTokens.path);
      if (local === null) {
        console.log(`  note: not installed: ${lockedTokens.path}`);
      } else if (local !== actual) {
        console.log(`  DRIFT local     ${shortHash(local)} (upstream ${shortHash(actual)})`);
        problems.push(`tokens: local ${lockedTokens.path} modified`);
      } else {
        console.log(`  OK    local     ${shortHash(local)}`);
      }
    }
    if (update) lockedTokens.sha256 = actual;
  } catch (error) {
    problems.push(`tokens: ${error.message}`);
  }
}

if (update) {
  const nextLock = {
    ...lock.lock,
    registry: lock.lock.registry ?? lock.base,
    items: updatedItems,
  };
  writeFileSync(lockPath, `${JSON.stringify(nextLock, null, 2)}\n`);
  console.log(`\nregistry-check: updated ${lockPath}`);
}

if (problems.length > 0) {
  console.error(`\nregistry-check: ${problems.length} drift(s) against ${lock.base}`);
  for (const problem of problems) console.error(`  - ${problem}`);
  process.exit(1);
}

console.log(`\nregistry-check: ok (${lock.items.length} item(s) match ${lock.base})`);
