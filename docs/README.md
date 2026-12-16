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

The site is a static export (`output: 'export'`), not a Node.js server. `pnpm build` runs `next build` and `scripts/postbuild-export.mjs`, which publishes landing-page Markdown twins and `{url}.md` files, warns on Git LFS pointer files, and rejects `_redirects` rules that shadow exported `/docs/` assets.

```bash
pnpm build
pnpm preview
pnpm verify   # local offline check against out/ (the only gate)
```

`pnpm preview` serves `out/` with `npx serve`. `/` redirects to `/en`; page URLs use `/zh/...` and `/en/...`. Search is static: the build writes the search index at `/api/search`, and the browser downloads it and queries the index locally.

Cloudflare Pages settings: root directory `docs`, build command `pnpm install --frozen-lockfile && pnpm build`, build output directory `out`, production branch `main`, `NODE_VERSION=24` (also pinned in `docs/.nvmrc`) and `PNPM_VERSION=10.32.1`. `public/_redirects` handles the `/` redirect, legacy unprefixed `/docs` URLs, and the `/zh/docs` entry; `public/index.html` is the equivalent redirect for static servers that do not read `_redirects`. `metadataBase` and `siteUrl` read `NEXT_PUBLIC_SITE_URL` and default to `https://eval.agore.dev`.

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

## Shared UI and tokens

The header, footer, mark, Mermaid renderer and live terminal come from the
native Agore shadcn registry. `components.json` registers
`@agore` (`https://agore.dev/r/{name}.json`), and the copied sources live in
`components/agore/` plus `styles/agore-tokens.css`.

```bash
pnpm dlx shadcn@latest add @agore/agore-shell --overwrite
```

`pnpm build` and `pnpm verify` are completely offline: CI never contacts
`agore.dev`. `app/global.css` imports `styles/agore-tokens.css` and only
overrides the site accent (periwinkle, `--brand-periwinkle-ink` in light mode).
`components/home-header.tsx` binds the shared `AgoreHeader` props for the
landing page; docs pages use Fumadocs `DocsLayout`.

`scripts/verify-site.mjs` is the offline merge gate against `out/`: every
sitemap URL, its `{url}.md` twin, canonical uniqueness, `en`/`zh`/`x-default`
hreflang, every internal `href`/`src`, and every `llms.txt` link. Live coverage
belongs to the hub's scheduled health workflow.

## Add a page

1. Add `content/docs/zh/<user|contributor>/<section>/<page>.mdx` with frontmatter `title`, `description`, `icon`.
2. Add the page to the nearest `meta.json` `pages` array.
3. Run `./dx docs-build` and check external links manually.

Reference pages must be verified against source code in `internal/` — do not write them from memory.
