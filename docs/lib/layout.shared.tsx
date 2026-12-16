import type { BaseLayoutProps } from 'fumadocs-ui/layouts/shared';
import { uiTranslations } from 'fumadocs-ui/i18n';
import { AgoreMark } from '@/components/agore/agore-mark';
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
  const zh = locale === 'zh';
  const projects = [
    {
      text: 'agore.dev',
      url: 'https://agore.dev',
      description: zh ? '生态门户与博客' : 'Ecosystem hub and blog',
    },
    {
      text: 'agore-skill',
      url: 'https://skill.agore.dev',
      description: zh ? 'Skill 生产端 CLI' : 'The skill production-side CLI',
    },
    {
      text: 'agore-eval',
      url: 'https://eval.agore.dev',
      description: zh ? '无侵入 Agent 评测框架' : 'Non-intrusive agent evaluation',
    },
  ];
  return projects.map((p) => ({
    icon: <AgoreMark className="size-5" />,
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
  return {
    nav: {
      title: (
        <span className="inline-flex items-center gap-2">
          <span className="inline-flex items-center gap-2">
            <AgoreMark className="size-5 translate-y-px" />
            <span className="inline-flex items-baseline gap-2">
              <span className="text-[15px] leading-none font-semibold tracking-tight">agore</span>
              <span aria-hidden className="h-3 w-px self-center translate-y-px bg-foreground/25" />
              <span className="text-[11px] leading-none font-bold tracking-[0.22em] text-primary">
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
              text: locale === 'zh' ? '用户文档' : 'User docs',
              url: `/${locale}/docs/user`,
              active: 'nested-url' as const,
            },
            {
              text: locale === 'zh' ? '贡献者文档' : 'Contributor docs',
              url: `/${locale}/docs/contributor`,
              active: 'nested-url' as const,
            },
            {
              type: 'menu' as const,
              text: locale === 'zh' ? '生态' : 'Ecosystem',
              items: ecosystemItems(locale),
            },
          ],
        }
      : {}),
  };
}
