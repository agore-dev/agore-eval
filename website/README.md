# Agore Eval Docs

The documentation site for [Agore Eval](../README.md).

## Stack

- [Next.js](https://nextjs.org) 16
- [Fumadocs](https://fumadocs.dev) (framework mode, Base UI)
- [shadcn/ui](https://ui.shadcn.com) + [Magic UI](https://magicui.design)
- Tailwind CSS v4
- i18n via Fumadocs (`zh` default, `en` fallback)

## Develop

From the repo root, prefer the unified `dx` entry (`./dx docs-dev`, `./dx docs-build`, `./dx docs-types`) — tasks are defined in `mise.toml`. The npm commands below remain valid inside `website/`.

```bash
npm install
npm run dev
```

Open `http://localhost:3000`. `/` is Chinese; `/en` is English.

## Build

```bash
npm run build
npm run start
```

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
