# Agore Eval Docs

The documentation site for [Agore Eval](../README.md).

## Stack

- [Next.js](https://nextjs.org) 16
- [Fumadocs](https://fumadocs.dev) (framework mode, Base UI)
- [shadcn/ui](https://ui.shadcn.com) + [Magic UI](https://magicui.design)
- Tailwind CSS v4
- i18n via Fumadocs (`zh` only, explicit `/zh` prefix)

## Develop

From the repo root, prefer the unified `dx` entry (`./dx docs-dev`, `./dx docs-build`, `./dx docs-types`) — tasks are defined in `mise.toml`. The npm commands below remain valid inside `docs/`.

```bash
pnpm install
pnpm dev
```

Open `http://localhost:3000`. `/zh` is the only locale; `/` redirects to `/zh`.

## Build

The site is a static export (`output: 'export'`), not a Node.js server. `pnpm build` writes the complete site to `out/`, checks that directory for Git LFS pointer files, and verifies that every `/docs/` static asset referenced by the content exists in `public/` and `out/` and is not shadowed by a `_redirects` rule.

```bash
pnpm build
pnpm preview
pnpm verify   # full local check against out/ (no network; the only gate)
```

`pnpm preview` serves `out/` with `npx serve`. `/` redirects to `/zh`; page URLs use `/zh/...`. Search is static: the build writes `out/api/search.json`, and the browser downloads it and queries the index locally.

Cloudflare Pages settings: root directory `docs`, build command `pnpm install --frozen-lockfile && pnpm build`, build output directory `out`, production branch `main`, `NODE_VERSION=24` (also pinned in `docs/.nvmrc`) and `PNPM_VERSION=10.32.1`. `public/_redirects` handles the `/` redirect, the retired `/en` prefix (forwarded to its `/zh` mirror), legacy unprefixed `/docs` URLs, and the `/zh/docs` entry; `public/index.html` is the equivalent redirect for static servers that do not read `_redirects`. `metadataBase` and `siteUrl` read `NEXT_PUBLIC_SITE_URL` and default to `https://eval.agore.dev`.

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

Chinese is the only locale, and every URL carries the explicit `/zh` prefix. The retired `/en` prefix redirects to its `/zh` mirror.

## Shared UI registry (v2)

The header, footer and brand mark come from the Agore shadcn registry; the
tokens come from its published CSS artifact. The registry copies source into
this repository, so the lock and CI are the only version control.

| Item                     | v2 URL                                             | Local file                        |
| ------------------------ | -------------------------------------------------- | --------------------------------- |
| `agore-header`           | `https://agore.dev/r/v2/agore-header.json`         | `components/agore-header.tsx`     |
| `agore-footer`           | `https://agore.dev/r/v2/agore-footer.json`         | `components/agore-footer.tsx`     |
| `agore-mark`             | `https://agore.dev/r/v2/agore-mark.json`           | `components/ui/agore-mark.tsx`    |
| `agore-diagram-renderer` | `https://agore.dev/r/v2/agore-diagram-renderer.json` | `scripts/lib/diagram-renderer.mjs` |
| tokens                   | `https://agore.dev/tokens/v2.css`                  | `brand/agore-tokens-v2.css`       |

`components/site-header.tsx` binds the props-driven header to this site: nav
items, the GitHub link, and the Fumadocs language and theme controls.

`registry.lock.json` records item URLs, every installed file's SHA-256 and the
token CSS hash. `scripts/registry-install.mjs` and
`scripts/registry-check.mjs` are vendored from `agore.dev` and never contact
`ui.shadcn.com`:

```bash
pnpm registry:install   # rewrite files from the locked URLs
pnpm registry:check     # CI: upstream, lock and local must agree
```

`brand/agore-tokens-v2.css` is imported first in `app/globals.css`. It ships
the `--agore-*` namespace plus the hub's core palette; the site's own `:root`
and `.dark` rules follow the import, so core tokens stay owned by this site.
`--primary` resolves to `var(--brand-periwinkle-ink)` (#5146b8).

`app/sitemap.ts` and `app/robots.ts` are static metadata routes driven by the
source loader. Docs pages and the landing page carry canonical plus
`zh`/`x-default` hreflang. The bare root is left out of the sitemap on
purpose: it redirects to `/zh`, and a sitemap must only list URLs that answer
200.

`scripts/verify-site.mjs` is the merge gate and runs only against `out/`,
with no network: every sitemap URL, its `.md` twin (`/zh/docs/.../page.md`),
canonical uniqueness, hreflang, every internal link and every `llms.txt` link.
There is no live sampling mode; live coverage belongs to the hub's scheduled
health workflow, which asserts language roots, sitemap sizes, sampled `.md`
responses, registry endpoints and a full crawl of all three sites. The
script's `--full` mode (explicit `agore-health/1.0` User-Agent, concurrency 2)
exists only as that health crawl and is never a deploy or merge gate.

## Add a page

1. Add `content/docs/zh/<user|contributor>/<section>/<page>.mdx` with frontmatter `title`, `description`, `icon`.
2. Add the page to the nearest `meta.json` `pages` array.
3. Run `./dx docs-build` and check external links manually.

Reference pages must be verified against source code in `internal/` — do not write them from memory.
