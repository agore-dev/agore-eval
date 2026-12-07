import { i18n } from './i18n';

export const appName = 'agore-eval';
export const appDescription =
  '无侵入、黑盒的 Agent 评测框架：用可复用 Benchmark 把 Agent、Model、Skill 组成矩阵逐格运行。';
export const docsRoute = '/docs';
export const docsImageRoute = '/og/docs';
export const docsContentRoute = '/llms.mdx/docs';

/**
 * The deployment origin of the docs site. Overridable through
 * `NEXT_PUBLIC_SITE_URL` (canonical and OG URLs resolve against it).
 */
export const siteUrl = process.env.NEXT_PUBLIC_SITE_URL ?? 'https://eval.agore.dev';

export const gitConfig = {
  user: 'agore-dev',
  repo: 'agore-eval',
  branch: 'main',
};

const getContentUrl = (segments: string[]) => `${docsContentRoute}/${segments.join('/')}`;

function localeSegments(page: { slugs: string[]; locale?: string }): string[] {
  return page.locale ? [page.locale, ...page.slugs] : [...page.slugs];
}

/**
 * Split a locale prefix from a route's catch-all segments. Generated URLs for
 * per-page assets/content always start with the locale (`/zh/...` or `/en/...`),
 * while the route itself is mounted at the root.
 */
export function splitLocaleSegment(segments: string[]): {
  locale: string;
  segments: string[];
} {
  const [first, ...rest] = segments;
  if (first && (i18n.languages as string[]).includes(first)) {
    return { locale: first, segments: rest };
  }
  return { locale: i18n.defaultLanguage, segments };
}

export function getPageMarkdownUrl(page: { slugs: string[]; locale?: string }) {
  const segments = [...localeSegments(page), 'content.md'];
  return { segments, url: getContentUrl(segments) };
}

const getImageUrl = (segments: string[]) => `${docsImageRoute}/${segments.join('/')}`;

export function getPageImageUrl(page: { slugs: string[]; locale?: string }) {
  const segments = [...localeSegments(page), 'image.png'];
  return { segments, url: getImageUrl(segments) };
}
