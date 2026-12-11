import type { MetadataRoute } from 'next';
import { i18n } from '@/lib/i18n';
import { siteUrl } from '@/lib/shared';
import { source } from '@/lib/source';

// `output: 'export'` has no server runtime; emit one static sitemap at build.
export const dynamic = 'force-static';

/**
 * Every indexable URL: the landing page and all documentation pages.
 *
 * The bare root is deliberately absent: it is a redirect to `/zh` (through
 * `public/_redirects` and `public/index.html`), and `sitemap.xml` must only
 * list URLs that answer 200.
 */
export default function sitemap(): MetadataRoute.Sitemap {
  const urls = new Set<string>();

  for (const lang of i18n.languages) {
    urls.add(`${siteUrl}/${lang}`);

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
