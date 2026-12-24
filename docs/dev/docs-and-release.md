# Docs & release

> Contributor engineering docs. The user-facing documentation lives at [eval.agore.dev](https://eval.agore.dev/en/docs); these pages describe the repository itself.

## Maintaining the docs site

Documentation lives under `docs/content/docs/{zh,en}/` in a flat two-level hierarchy mirrored across both locales. Feature pages (`evaluate`, `recording`, `quickstart`) are React pages in `docs/app/[lang]/(home)/`, and contributor engineering docs live in `docs/dev/`:

```text
docs/content/docs/{zh,en}/
├── index.mdx        # Docs & reference overview
└── reference/       # CLI & config reference (6 pages)

docs/app/[lang]/(home)/
├── page.tsx         # Landing page
├── evaluate/        # Feature page: evaluation & matrix
├── recording/       # Feature page: recording & replay
└── quickstart/      # Feature page: quickstart walkthrough

docs/dev/            # Contributor engineering docs (this directory)
```

### Adding or editing pages

1. Create or update matching `.mdx` files under both `zh/` and `en/`, and keep each folder's `meta.json` in sync (every page needs `title`, `description`, and `icon` frontmatter). Feature pages are bilingual inside a single `page.tsx` (`isZh` branches).
2. To re-record terminal GIFs, run `./dx docs-snapshots` (splits the master tape via `demo/docs/split.py` into `docs/public/docs/terminal/`; requires `vhs`, `ffmpeg`, `ttyd`). If a command produces no noteworthy output, state the expected outcome in one sentence instead of leaving empty terminal boxes.
3. After editing Excalidraw sources, run `./dx diagrams` to regenerate `docs/public/docs/diagrams/*.svg`.
4. When pages move, keep `docs/public/_redirects` in sync so old bookmarks 301 to the new routes, and always verify before committing:

```bash
./dx docs-types   # next typegen + tsc --noEmit
./dx docs-build   # static export to docs/out + asset & _redirects checks
./dx docs-dev     # preview locally at http://localhost:3000
```

### Writing style & bilingual rules

Write in a direct Engineer-to-Engineer voice, authoring each locale natively rather than translating word-for-word:

- **Use second person ("you" / "你")**: lead with the goal and runnable commands; drop meta-talk ("This page describes...", "Reference docs state facts...").
- **Use steps only for real sequences**: present parallel options (scorers, drivers, install methods) under clear headings instead of forced Step 1..N numbering.
- **Consistent terms & formatting**:
  - Keep proper/technical names verbatim: `Agent`, `Benchmark`, `Evaluation`, `Skill`, `SKILL.md`, `MCP`, `Driver`, `Mock`, `CLI`, `YAML`, `JSON`, `HTML`, `CI`, `PR`, `models.dev`, `tinyMMLU`.
  - Avoid literal translations in English (use `failure context`, `stays focused`, `the simplest alternative`).
  - Keep complete YAML snippets valid under `agore-eval inspect` (label partial snippets with `# <filename> excerpt`). Describe Charm v2 inline live progress and the self-contained offline `report.html` in prose instead of embedding interactive keymap components.
- **Document the current release only**: keep internal paths and `./dx` in contributor docs (`docs/dev/`) so website docs strictly describe the installed `agore-eval` binary.

---

## Release process & artifacts

Releases are tagged and pushed by human maintainers (automation and agents stop at local commits).

### 1. Pre-release check

1. Update `CHANGELOG.md` (promote `[Unreleased]` to the target version and date) and commit all changes.
2. Run the 12-step pre-release gate (`check`, `docs-types`, `docs-build`, `git diff --check`, `goreleaser check`, `go mod tidy`, `inspect` across all examples, offline lock verification, `skills-lock.json`, and clean working tree):

```bash
./dx release-check
```

3. Confirm `main` CI is green.

### 2. Tag and trigger automated release

```bash
git tag -a vX.Y.Z -m "vX.Y.Z"
git push origin vX.Y.Z
```

`.github/workflows/release.yml` triggers on `v*` tags and runs two jobs:

1. **`check`**: full checkout, mise toolchain setup, and `./dx release-check`.
2. **`goreleaser`**: runs with `contents: write` and `id-token: write`, installs cosign, executes `goreleaser release --clean`, and publishes archives, checksums, and keyless signatures to GitHub Releases.

### 3. Build matrix & archive contents

| Item | Specification |
|---|---|
| Matrix | `darwin`, `linux`, `windows` × `amd64`, `arm64` (`CGO_ENABLED=0`) |
| Build flags | `-trimpath`, `-s -w`; entrypoint `./cmd/agore-eval` |
| Archives | `tar.gz` (`zip` on Windows) containing `agore-eval`, `LICENSE`, `README.md`, `CHANGELOG.md` |
| Injected metadata | `-ldflags -X` sets `internal/cli.Version`, `Commit`, `Date` (printed by `agore-eval version`) |
| Changelog filters | Excludes `docs:`, `test:`, `chore:`, `copy:`, and `ci:` commits |

### 4. Verify archives & cosign signatures

After release, download an archive, run `agore-eval version`, and verify both SHA-256 checksums and the cosign keyless signature:

```bash
# Linux (on macOS use: shasum -a 256 -c checksums.txt)
sha256sum -c checksums.txt

# Verify cosign keyless signature
cosign verify-blob --signature checksums.txt.sig \
  --certificate checksums.txt.pem \
  --certificate-identity-regexp "^https://github.com/agore-dev/agore-eval" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt
```
