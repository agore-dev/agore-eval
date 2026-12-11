import type { BaseLayoutProps } from 'fumadocs-ui/layouts/shared';
import { uiTranslations } from 'fumadocs-ui/i18n';
import { BrandLogo, BrandSymbol } from '@/components/brand-logo';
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
 * Ecosystem menu shared by nav and footer. Each project carries its unique
 * accent: hub keeps the dual colors, skill is mint, eval is periwinkle.
 */
function ecosystemItems() {
  const projects = [
    {
      text: 'agore.dev',
      url: 'https://agore.dev',
      strokes: ['#68E0B4', '#8A8FF0'] as [string, string],
      description: '生态门户与博客',
    },
    {
      text: 'agore-skill',
      url: 'https://skill.agore.dev',
      strokes: ['#68E0B4', '#68E0B4'] as [string, string],
      description: 'Skill 生产端 CLI',
    },
    {
      text: 'agore-eval',
      url: 'https://eval.agore.dev',
      strokes: ['#8A8FF0', '#8A8FF0'] as [string, string],
      description: '无侵入 Agent 评测框架',
    },
  ];
  return projects.map((p) => ({
    icon: <BrandSymbol className="size-5" strokes={p.strokes} />,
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
