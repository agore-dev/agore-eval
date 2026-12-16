import { createGetUrl } from 'fumadocs-core/source';
import { i18n } from './i18n';

export const appName = 'agore-eval';
export const appDescription =
  '无侵入、黑盒的 Agent 评测框架：用可复用 Benchmark 把 Agent、Model、Skill 组成矩阵逐格运行。';
export const docsRoute = '/docs';
export const docsImageRoute = '/og/docs';

export const siteUrl = process.env.NEXT_PUBLIC_SITE_URL ?? 'https://eval.agore.dev';

export const gitConfig = {
  user: 'agore-dev',
  repo: 'agore-eval',
  branch: 'main',
};

const getImageUrl = createGetUrl(docsImageRoute, i18n);

export function getPageImageUrl(page: { slugs: string[]; locale?: string }) {
  const segments = [...page.slugs, 'image.png'];
  return { segments, url: getImageUrl(segments, page.locale) };
}
