'use client';

import { usePathname } from 'next/navigation';
import { AgoreHeader } from '@/components/agore/agore-header';
import { AgoreLanguageSwitcher } from '@/components/agore/agore-language-switcher';
import { AgoreThemeToggle } from '@/components/agore/agore-theme-toggle';
import { gitConfig } from '@/lib/shared';

const localeLabels: Record<string, string> = { en: 'EN', zh: '中文' };

/** Homepage header binding for the shared Agore shell. */
export function HomeHeader({ lang }: { lang: string }) {
  const pathname = usePathname() ?? '';
  const zh = lang === 'zh';
  const navItems = [
    { label: zh ? '评估' : 'Evaluate', href: `/${lang}/evaluate` },
    { label: zh ? '流量录制' : 'Recording', href: `/${lang}/recording` },
    { label: zh ? '快速开始' : 'Quickstart', href: `/${lang}/quickstart` },
    { label: zh ? '参考' : 'Reference', href: `/${lang}/docs` },
  ].map((item) => ({ ...item, active: pathname === item.href || (item.href !== `/${lang}/docs` && pathname.startsWith(`${item.href}/`)) }));
  return (
    <AgoreHeader homeHref={`/${lang}`} product={{ label: 'EVAL' }} brandLabel={zh ? 'Agore Eval 首页' : 'Agore Eval home'}
      navLabel={zh ? '主导航' : 'Main'} menuLabel={zh ? '打开菜单' : 'Open menu'}
      closeMenuLabel={zh ? '关闭菜单' : 'Close menu'}
      menuDialogLabel={zh ? '导航菜单' : 'Navigation menu'}
      navItems={navItems}
      actions={<>
        <a href={`https://github.com/${gitConfig.user}/${gitConfig.repo}`} target="_blank" rel="noreferrer" aria-label="GitHub"
          className="inline-flex size-8 shrink-0 items-center justify-center rounded-none border border-transparent text-muted-foreground transition-colors hover:border-border hover:bg-muted hover:text-foreground">
          <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden className="size-4"><path d="M12 .5a11.5 11.5 0 0 0-3.64 22.42c.58.1.79-.25.79-.55v-2.1c-3.2.7-3.88-1.36-3.88-1.36-.53-1.33-1.29-1.69-1.29-1.69-1.05-.72.08-.7.08-.7 1.16.08 1.78 1.2 1.78 1.2 1.04 1.77 2.72 1.26 3.38.96.1-.75.4-1.26.73-1.55-2.55-.29-5.24-1.28-5.24-5.7 0-1.25.45-2.28 1.19-3.08-.12-.29-.52-1.46.11-3.04 0 0 .96-.31 3.16 1.18a10.9 10.9 0 0 1 5.75 0c2.2-1.49 3.16-1.18 3.16-1.18.63 1.58.23 2.75.11 3.04.74.8 1.19 1.83 1.19 3.08 0 4.43-2.7 5.4-5.26 5.69.41.36.78 1.06.78 2.14v3.17c0 .3.2.66.8.55A11.5 11.5 0 0 0 12 .5Z" /></svg>
        </a>
        <AgoreLanguageSwitcher ariaLabel={zh ? '切换语言' : 'Switch language'}
          items={['en', 'zh'].map((value) => ({
            value, label: localeLabels[value] ?? value, href: `/${value}${pathname.slice(lang.length + 1)}`, active: value === lang,
          }))} />
        <AgoreThemeToggle labels={zh
          ? { toggle: '切换主题', light: '浅色', dark: '深色', system: '跟随系统' }
          : { toggle: 'Toggle theme', light: 'Light', dark: 'Dark', system: 'System' }} />
      </>} />
  );
}
