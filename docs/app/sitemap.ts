import type { MetadataRoute } from 'next';
import { i18n } from '@/lib/i18n';
import { siteUrl } from '@/lib/shared';
import { source } from '@/lib/source';

// `output: 'export'` has no server runtime; emit one static sitemap at build.
export const dynamic = 'force-static';

/**
 * Every indexable URL: the bare root, both landing pages and all
 * documentation pages. English pages without their own MDX file come from
 * `fallbackLanguage: 'zh'`, and the loader still gives them `/en/...` URLs,
 * so the English set stays complete.
 */
export default function sitemap(): MetadataRoute.Sitemap {
  const urls = new Set<string>([`${siteUrl}/`]);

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
