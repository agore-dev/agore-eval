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
npm install
npm run dev
```

Open `http://localhost:3000`. `/zh` is Chinese; `/en` is English.

## Build

The site is a static export (`output: 'export'`), not a Node.js server. `npm run build` writes the complete site to `out/`, checks that directory for Git LFS pointer files, and verifies that every `/docs/` static asset referenced by the content exists in `public/` and `out/` and is not shadowed by a `_redirects` rule.

```bash
npm run build
npm run preview
```

`npm run preview` serves `out/` with `npx serve`. `/` redirects to `/zh`; page URLs use `/zh/...` and `/en/...`. Search is static: the build writes `out/api/search.json`, and the browser downloads it and queries the index locally.

Cloudflare Pages settings: root directory `docs`, build command `npm ci && npm run build`, build output directory `out`. `public/_redirects` handles the `/` redirect, legacy unprefixed `/docs` URLs, and the `/zh/docs` entry; `public/index.html` is the equivalent redirect for static servers that do not read `_redirects`. Set `NEXT_PUBLIC_SITE_URL` to the production origin when using a custom domain; absolute OG metadata defaults to `https://agore-eval.pages.dev`.

Pages installs dependencies with npm because `package-lock.json` is the only lockfile, so the build command must not depend on a pnpm-managed store. A `pnpm build` command still works after that install: it runs `next` from the local `node_modules/.bin`, which `npm ci` populated. Moving to a pnpm lockfile would require changing the install command as well.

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

Chinese is the default locale and hides the `/zh` prefix. English pages fall back to Chinese until translated.

## Add a page

1. Add `content/docs/zh/<user|contributor>/<section>/<page>.mdx` with frontmatter `title`, `description`, `icon`.
2. Add the page to the nearest `meta.json` `pages` array.
3. Run `./dx docs-build` and check external links manually.

Reference pages must be verified against source code in `internal/` — do not write them from memory.
