import type { BaseLayoutProps } from 'fumadocs-ui/layouts/shared';
import { uiTranslations } from 'fumadocs-ui/i18n';
import { AgoreIcon } from '@/components/agore/agore-mark';
import { gitConfig } from './shared';
import { i18n } from './i18n';

export const translations = i18n
  .translations()
  .extend(uiTranslations())
  .add({
    zh: {
      displayName: '中文',
    },
  });

/**
 * Ecosystem menu shared by nav and footer. Every entry uses the standard
 * Agore mark; projects are told apart by name and description, with each
 * site's accent living in its own theme, not in the symbol.
 */
function ecosystemItems(locale: string) {
  const isZh = locale === 'zh';
  const projects = [
    {
      text: 'agore.dev',
      url: `https://agore.dev/${locale}`,
      description: isZh ? 'Agore 官网与博客' : 'Agore hub and blog',
    },
    {
      text: 'agore-skill',
      url: `https://skill.agore.dev/${locale}`,
      description: isZh ? 'Agent Skill 生命周期 CLI' : 'Agent Skill lifecycle CLI',
    },
    {
      text: 'agore-eval',
      url: `https://eval.agore.dev/${locale}`,
      description: isZh ? '无侵入 Agent 评测框架' : 'Non-intrusive agent evaluation',
    },
  ];
  return projects.map((p) => ({
    icon: <AgoreIcon className="size-5" />,
    text: p.text,
    description: p.description,
    url: p.url,
    external: true,
  }));
}

export function baseOptions(
  locale: string,
  { links = true }: { links?: boolean } = {},
): BaseLayoutProps {
  const isZh = locale === 'zh';
  return {
    nav: {
      title: (
        <span className="inline-flex items-center gap-2">
          <span className="inline-flex items-center gap-2">
            <AgoreIcon className="size-6" />
            <span className="inline-flex items-center gap-2">
              <span className="text-[15px] leading-none font-semibold tracking-[-0.045em] -translate-y-[0.5px]">agore</span>
              <span aria-hidden className="h-3.5 w-px bg-foreground/20" />
              <span className="text-[11px] leading-none font-bold tracking-[0.2em] translate-y-[0.5px] text-primary">
                EVAL
              </span>
            </span>
          </span>
          <span className="rounded-full border px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground align-middle">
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
              text: isZh ? '快速开始' : 'Quickstart',
              url: `/${locale}/docs/quickstart`,
              active: 'url' as const,
            },
            {
              text: isZh ? '文档' : 'Docs',
              url: `/${locale}/docs`,
              active: 'nested-url' as const,
            },
            {
              text: isZh ? 'CLI 参考' : 'CLI reference',
              url: `/${locale}/docs/reference/cli`,
              active: 'url' as const,
            },
            {
              type: 'menu' as const,
              text: isZh ? '生态' : 'Ecosystem',
              items: ecosystemItems(locale),
            },
          ],
        }
      : {}),
  };
}
