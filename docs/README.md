# Agore Eval Docs

The documentation site for [Agore Eval](../README.md).

## Stack

- [Next.js](https://nextjs.org) 16
- [Fumadocs](https://fumadocs.dev) (framework mode, Base UI)
- [shadcn/ui](https://ui.shadcn.com) + [Magic UI](https://magicui.design)
- Tailwind CSS v4
- i18n via Fumadocs (`zh` default, `en` fallback)

## Develop

From the repo root, prefer the unified `dx` entry (`./dx docs-dev`, `./dx docs-build`, `./dx docs-types`) — tasks are defined in `mise.toml`. The npm commands below remain valid inside `docs/`.

```bash
pnpm install
pnpm dev
```

Open `http://localhost:3000`. `/zh` is Chinese; `/en` is English; `/`
redirects to `/en`.

## Build

The site is a static export (`output: 'export'`), not a Node.js server. `pnpm build` writes the complete site to `out/`, checks that directory for Git LFS pointer files, and verifies that every `/docs/` static asset referenced by the content exists in `public/` and `out/` and is not shadowed by a `_redirects` rule.

```bash
pnpm build
pnpm preview
```

`pnpm preview` serves `out/` with `npx serve`. `/` redirects to `/en`; page URLs use `/zh/...` and `/en/...`. Search is static: the build writes `out/api/search.json`, and the browser downloads it and queries the index locally.

Cloudflare Pages settings: root directory `docs`, build command `pnpm install --frozen-lockfile && pnpm build`, build output directory `out`, production branch `main`. `public/_redirects` handles the `/` redirect, legacy unprefixed `/docs` URLs, and the `/zh/docs` entry; `public/index.html` is the equivalent redirect for static servers that do not read `_redirects`. `metadataBase` and `siteUrl` read `NEXT_PUBLIC_SITE_URL` and default to `https://eval.agore.dev`.

pnpm is the only package manager: `pnpm-lock.yaml` is the lockfile and `package-lock.json` has been removed, so Pages installs with pnpm.

The build checks `out/` for Git LFS pointer files and warns when image assets were checked out without LFS. Set `STATIC_EXPORT_STRICT=1` to turn that warning into a build failure.

## Content

```text
content/docs/zh/
├── index.mdx
├── user/
│   ├── tutorials/
│   ├── how-to-guides/
│   ├── reference/
│   └── explanation/
└── contributor/
    ├── tutorials/
    ├── how-to-guides/
    ├── reference/
    └── explanation/
```

The structure follows Diátaxis: tutorials, how-to guides, reference, explanation. Keep each type in its own directory; do not mix procedure into reference or theory into tutorials.

Chinese is the default locale, but every URL carries an explicit prefix (`/zh/...`, `/en/...`). English pages fall back to Chinese until translated.

## Shared UI registry

The brand mark and footer come from the Agore shadcn registry:

| Item           | v1 URL                                      | Local file                     |
| -------------- | ------------------------------------------- | ------------------------------ |
| `agore-mark`   | `https://agore.dev/r/v1/agore-mark.json`     | `components/ui/agore-mark.tsx` |
| `agore-footer` | `https://agore.dev/r/v1/agore-footer.json`   | `components/agore-footer.tsx`  |
| `agore-tokens` | `https://agore.dev/r/v1/agore-tokens.json`   | CSS only (`app/globals.css`)   |

`registry.lock.json` records item names, URLs and file SHA-256. Upgrade by
re-adding an item, then diff against the lock and the local wrapper:

```bash
npx shadcn@latest add https://agore.dev/r/v1/agore-footer.json
shasum -a 256 components/agore-footer.tsx
```

`shadcn add` also contacts `ui.shadcn.com` for the base colour, so it needs
network access even for a local registry URL.

The shared components read semantic and `--brand-*` tokens only. This site
keeps `--primary: var(--brand-periwinkle-ink)` (#5146b8); `agore-tokens`
adds `--agore-*` namespace defaults and never writes core tokens.

`app/sitemap.ts` and `app/robots.ts` are static metadata routes driven by the
source loader, and docs pages now carry canonical plus `en`/`zh` hreflang.

## Add a page

1. Add `content/docs/zh/<user|contributor>/<section>/<page>.mdx` with frontmatter `title`, `description`, `icon`.
2. Add the page to the nearest `meta.json` `pages` array.
3. Run `./dx docs-build` and check external links manually.

Reference pages must be verified against source code in `internal/` — do not write them from memory.
