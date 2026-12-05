import type { BaseLayoutProps } from 'fumadocs-ui/layouts/shared';
import { uiTranslations } from 'fumadocs-ui/i18n';
import { appName, gitConfig } from './shared';
import { i18n } from './i18n';

export const translations = i18n
  .translations()
  .extend(uiTranslations())
  .add({
    zh: {
      displayName: '中文',
    },
    en: {
      displayName: 'English',
    },
  });

export function baseOptions(
  locale: string,
  { links = true }: { links?: boolean } = {},
): BaseLayoutProps {
  return {
    nav: {
      title: (
        <span className="font-semibold tracking-tight">
          {appName}
          <span className="ml-2 rounded-full border px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground align-middle">
            alpha
          </span>
        </span>
      ),
      url: `/${locale}`,
    },
    githubUrl: `https://github.com/${gitConfig.user}/${gitConfig.repo}`,
    ...(links
      ? {
          links: [
            {
              text: locale === 'zh' ? '文档' : 'Docs',
              url: `/${locale}/docs`,
            },
            {
              text: locale === 'zh' ? '教程' : 'Tutorial',
              url: `/${locale}/docs/user/tutorials`,
            },
            {
              text: locale === 'zh' ? '贡献者' : 'Contributors',
              url: `/${locale}/docs/contributor`,
            },
          ],
        }
      : {}),
  };
}
