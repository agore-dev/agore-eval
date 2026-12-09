'use client';

import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { Languages } from 'lucide-react';
import { LanguageSelect } from 'fumadocs-ui/layouts/shared/slots/language-select';
import { ThemeSwitch } from 'fumadocs-ui/layouts/shared/slots/theme-switch';
import { AgoreHeader } from '@/components/agore-header';
import { gitConfig } from '@/lib/shared';

function GithubIcon(props: React.ComponentProps<'svg'>) {
  return (
    <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden {...props}>
      <path d="M12 .5a11.5 11.5 0 0 0-3.64 22.42c.58.1.79-.25.79-.55v-2.1c-3.2.7-3.88-1.36-3.88-1.36-.53-1.33-1.29-1.69-1.29-1.69-1.05-.72.08-.7.08-.7 1.16.08 1.78 1.2 1.78 1.2 1.04 1.77 2.72 1.26 3.38.96.1-.75.4-1.26.73-1.55-2.55-.29-5.24-1.28-5.24-5.7 0-1.25.45-2.28 1.19-3.08-.12-.29-.52-1.46.11-3.04 0 0 .96-.31 3.16 1.18a10.9 10.9 0 0 1 5.75 0c2.2-1.49 3.16-1.18 3.16-1.18.63 1.58.23 2.75.11 3.04.74.8 1.19 1.83 1.19 3.08 0 4.43-2.7 5.4-5.26 5.69.41.36.78 1.06.78 2.14v3.17c0 .3.2.66.8.55A11.5 11.5 0 0 0 12 .5Z" />
    </svg>
  );
}

/**
 * Site binding for the shared, props-driven `agore-header` (registry v2).
 *
 * The registry component owns layout, scroll styling and the mobile panel.
 * Everything site-specific lives here: the wordmark, the docs nav, the
 * GitHub link and the language/theme controls from Fumadocs.
 */
export function SiteHeader({ lang }: { lang: string }) {
  const pathname = usePathname() ?? '';
  const zh = lang === 'zh';

  const navItems = [
    { label: zh ? '用户文档' : 'User docs', href: `/${lang}/docs/user` },
    { label: zh ? '贡献者文档' : 'Contributor docs', href: `/${lang}/docs/contributor` },
  ].map((item) => ({
    ...item,
    active: pathname === item.href || pathname.startsWith(`${item.href}/`),
  }));

  return (
    <AgoreHeader
      homeHref={`/${lang}`}
      brandName="agore-eval"
      navLabel={zh ? '主导航' : 'Main'}
      menuLabel={zh ? '打开菜单' : 'Open menu'}
      navItems={navItems}
      actions={
        <>
          <Link
            href={`https://github.com/${gitConfig.user}/${gitConfig.repo}`}
            target="_blank"
            rel="noreferrer"
            aria-label="GitHub"
            className="inline-flex size-8 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
          >
            <GithubIcon className="size-4" />
          </Link>
          <LanguageSelect
            aria-label={zh ? '切换语言' : 'Switch language'}
            className="inline-flex size-8 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
          >
            <Languages className="size-4" />
          </LanguageSelect>
          <ThemeSwitch />
        </>
      }
    />
  );
}
