'use client';

import { useI18n } from 'fumadocs-ui/contexts/i18n';
import { AgoreThemeToggle } from '@/components/agore/agore-theme-toggle';

/** Docs layout theme switch with localized, stateful labels. */
export function AgoreDocsThemeSwitch({ className }: { className?: string }) {
  const { locale } = useI18n();
  const isZh = locale === 'zh';
  return (
    <AgoreThemeToggle
      className={className}
      labels={isZh
        ? { toggle: '切换主题', light: '浅色', dark: '深色', system: '跟随系统' }
        : { toggle: 'Toggle theme', light: 'Light', dark: 'Dark', system: 'System' }}
    />
  );
}
