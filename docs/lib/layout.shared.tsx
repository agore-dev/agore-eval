import type { BaseLayoutProps } from 'fumadocs-ui/layouts/shared';
import { uiTranslations } from 'fumadocs-ui/i18n';
import { BrandLogo } from '@/components/brand-logo';
import { AgoreMark } from '@/components/ui/agore-mark';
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
function ecosystemItems() {
  const projects = [
    {
      text: 'agore.dev',
      url: 'https://agore.dev',
      description: '生态门户与博客',
    },
    {
      text: 'agore-skill',
      url: 'https://skill.agore.dev',
      description: 'Skill 生产端 CLI',
    },
    {
      text: 'agore-eval',
      url: 'https://eval.agore.dev',
      description: '无侵入 Agent 评测框架',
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
          <BrandLogo />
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
              text: '用户文档',
              url: `/${locale}/docs/user`,
              active: 'nested-url' as const,
            },
            {
              text: '贡献者文档',
              url: `/${locale}/docs/contributor`,
              active: 'nested-url' as const,
            },
            {
              type: 'menu' as const,
              text: '生态',
              items: ecosystemItems(),
            },
          ],
        }
      : {}),
  };
}
