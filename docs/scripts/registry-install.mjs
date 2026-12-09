#!/usr/bin/env node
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
  writeFile,
} from './lib/registry.mjs';

/**
 * Offline-friendly registry installer.
 *
 *   node scripts/registry-install.mjs --lock registry.lock.json --root .
 *
 * Reads the lock, fetches each item JSON by its locked URL, verifies the
 * published file hashes against the lock, then writes the files. It never
 * calls `shadcn`, so it works in an offline CI once the registry origin is
 * reachable; it does not contact ui.shadcn.com at all.
 */

const args = parseArgs(process.argv.slice(2));
const root = resolve(args.root ?? process.cwd());
const lockPath = resolve(args.lock ?? 'registry.lock.json');
const dryRun = Boolean(args['dry-run']);
const force = Boolean(args.force);

let lock;
try {
  lock = normalizeLock(readJson(lockPath), lockPath);
} catch (error) {
  console.error(`registry-install: cannot read ${lockPath}: ${error.message}`);
  process.exit(2);
}

const lockByName = new Map(lock.items.map((item) => [item.name, item]));
const lockByUrl = new Map(lock.items.map((item) => [item.url, item]));
const knownNames = new Set(lock.items.map((item) => item.name));

let written = 0;
let skipped = 0;
const problems = [];

for (const [index, item] of lock.items.entries()) {
  process.stdout.write(`\n${item.name}\n  ${item.url}\n`);

  let published;
  try {
    published = await fetchItem(item);
  } catch (error) {
    problems.push(`${item.name}: ${error.message}`);
    continue;
  }

  if (item.itemSha256 && sha256(published.text) !== item.itemSha256) {
    problems.push(
      `${item.name}: item JSON sha256 ${shortHash(sha256(published.text))} != lock ${shortHash(item.itemSha256)}`,
    );
    continue;
  }

  const files = published.json.files ?? [];
  if (files.length === 0) {
    if (item.cssVars.length > 0) {
      console.log(`  tokens only: ${item.cssVars.join(', ')} (no files to write)`);
    } else {
      console.log('  no files declared');
    }
    continue;
  }

  for (const [fileIndex, file] of files.entries()) {
    const target = targetFor(file, published.json.type, item, fileIndex);
    if (!target) {
      problems.push(`${item.name}: cannot map ${file.path} to a consumer path`);
      continue;
    }

    const content = file.content ?? '';
    const actual = sha256(content);
    const expected =
      item.files.find((entry) => entry.path === target)?.sha256 ??
      item.files[fileIndex]?.sha256 ??
      null;

    if (expected && expected !== actual) {
      const message = `${item.name}: ${target} published sha256 ${shortHash(actual)} != lock ${shortHash(expected)}`;
      if (!force) {
        problems.push(message);
        continue;
      }
      console.warn(`  ! ${message} (forced)`);
    }

    if (dryRun) {
      console.log(`  would write ${target} (${shortHash(actual)})`);
      skipped += 1;
      continue;
    }

    const absolute = writeFile(root, target, content);
    console.log(`  wrote ${target} (${shortHash(actual)})`);
    if (localHash(root, target) !== actual) {
      problems.push(`${item.name}: wrote ${target} but the hash does not round-trip`);
    }
    written += 1;
    void absolute;
  }

  for (const dependency of published.json.registryDependencies ?? []) {
    const name = dependency.split('/').pop()?.replace(/\.json$/, '');
    if (name && !knownNames.has(name)) {
      console.warn(`  ! dependency "${name}" is not pinned in ${lockPath}`);
    }
    const dependencyUrl = new URL(dependency, `${lock.base}/`).toString();
    if (!lockByUrl.has(dependencyUrl) && name && lockByName.has(name) === false) {
      console.warn(`  ! dependency URL is not in the lock: ${dependencyUrl}`);
    }
  }
}

const lockedTokens = lock.lock.tokens;
if (lockedTokens) {
  const url = new URL(lockedTokens.url, `${lock.base}/`).toString();
  process.stdout.write(`\ntokens\n  ${url}\n`);
  try {
    const css = await fetchText(url);
    const actual = sha256(css);
    if (lockedTokens.sha256 && lockedTokens.sha256 !== actual) {
      problems.push(
        `tokens: ${url} sha256 ${shortHash(actual)} != lock ${shortHash(lockedTokens.sha256)}`,
      );
    } else if (!dryRun && lockedTokens.path) {
      writeFile(root, lockedTokens.path, css);
      console.log(`  wrote ${lockedTokens.path} (${shortHash(actual)})`);
      written += 1;
    } else {
      console.log(`  verified ${shortHash(actual)}${lockedTokens.path ? ` (dry run: ${lockedTokens.path})` : ''}`);
    }
  } catch (error) {
    problems.push(`tokens: ${error.message}`);
  }
}

if (problems.length > 0) {
  console.error(`\nregistry-install: ${problems.length} problem(s)`);
  for (const problem of problems) console.error(`  - ${problem}`);
  process.exit(1);
}

console.log(
  `\nregistry-install: ${dryRun ? 'dry run complete' : `installed ${written} file(s)`} from ${lock.base}`,
);
if (skipped > 0) console.log(`  (${skipped} file(s) left unwritten by --dry-run)`);
