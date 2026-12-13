import { siteUrl, appName, appDescription } from '@/lib/shared';
import { i18n } from '@/lib/i18n';
import { source } from '@/lib/source';

export const revalidate = false;
export const dynamic = 'force-static';

/**
 * Bilingual `llms.txt`.
 *
 * Both locales get their own section: English pages are served from the same
 * content as Chinese through `fallbackLanguage: 'zh'`, and the loader resolves
 * `/en/...` URLs for them, so a flat walk over `source.getPages(lang)` lists
 * every page an agent can fetch.
 *
 * Every link is absolute (`https://eval.agore.dev/...`) and points at the
 * Markdown twin (`{page-url}.md`), which `scripts/postbuild-markdown.mjs`
 * publishes for the static export. That keeps `llms.txt` useful on its own:
 * an agent can follow a link without guessing the site origin or an internal
 * content route.
 */

const languageLabels: Record<string, string> = {
  en: 'English',
  zh: '中文（默认）',
};

function escapeLabel(value: string): string {
  return value.replace(/([[\]])/g, '\\$1');
}

function renderLanguage(lang: string): string {
  const pages = source.getPages(lang);
  const groups = new Map<string, typeof pages>();

  for (const page of pages) {
    const key = page.slugs[0] ?? '';
    const group = groups.get(key) ?? [];
    group.push(page);
    groups.set(key, group);
  }

  const lines: string[] = [`## ${languageLabels[lang] ?? lang}`, ''];

  for (const [key, group] of [...groups.entries()].sort(([a], [b]) => a.localeCompare(b))) {
    const heading = key
      ? (source.getPage([key], lang)?.data.title ?? key)
      : 'Pages';
    lines.push(`### ${heading}`, '');

    for (const page of [...group].sort((a, b) => a.url.localeCompare(b.url))) {
      const link = new URL(`${page.url}.md`, siteUrl).toString();
      const description = page.data.description?.trim();
      lines.push(
        `- [${escapeLabel(page.data.title)}](${link})${description ? `: ${description}` : ''}`,
      );
    }

    lines.push('');
  }

  return lines.join('\n').trim();
}

export function GET() {
  const body = [
    `# ${appName}`,
    '',
    `> ${appDescription}`,
    '',
    'Every page is published twice: the HTML page and its Markdown twin at `{page-url}.md`.',
    'Links below are absolute and point at the Markdown twin.',
    '',
    ...i18n.languages.map(renderLanguage),
    '',
  ].join('\n');

  return new Response(body, {
    headers: { 'Content-Type': 'text/plain; charset=utf-8' },
  });
}
