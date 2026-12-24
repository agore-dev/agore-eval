import type { MetadataRoute } from 'next';
import { i18n } from '@/lib/i18n';
import { siteUrl } from '@/lib/shared';
import { source } from '@/lib/source';

// `output: 'export'` has no server runtime; emit one static sitemap at build.
export const dynamic = 'force-static';

/**
 * Every indexable URL: both landing pages and all documentation pages.
 *
 * The bare root is deliberately absent: it is a redirect to `/en` (through
 * `public/_redirects` and `public/index.html`), and `sitemap.xml` must only
 * list URLs that answer 200. English pages without their own MDX file come
 * from `fallbackLanguage: 'zh'`, and the loader still gives them `/en/...`
 * URLs, so the English set stays complete.
 */
export default function sitemap(): MetadataRoute.Sitemap {
  const urls = new Set<string>();

  for (const lang of i18n.languages) {
    urls.add(`${siteUrl}/${lang}`);

    // Feature pages are React routes, not docs-source pages.
    for (const path of ['/evaluate', '/recording', '/quickstart']) {
      urls.add(`${siteUrl}/${lang}${path}`);
    }

    for (const page of source.getPages(lang)) {
      urls.add(new URL(page.url, siteUrl).toString());
    }
  }

  return [...urls].map((url) => ({
    url,
    changeFrequency: url.includes('/docs/') ? 'weekly' : 'monthly',
    priority: url.endsWith('/docs') || url.includes('/docs/') ? 0.7 : 1,
  }));
}
