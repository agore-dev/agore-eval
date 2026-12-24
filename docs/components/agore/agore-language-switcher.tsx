'use client';

import Link from 'next/link';

export interface AgoreLanguageItem {
  value: string; label: string; href: string; hrefLang?: string; lang?: string; active?: boolean;
}
export interface AgoreLanguageSwitcherProps {
  items: AgoreLanguageItem[]; ariaLabel?: string;
  onSelect?: (value: string) => void; className?: string;
}

/** Locale switcher pill; renders nothing with fewer than two locales. */
export function AgoreLanguageSwitcher({ items, ariaLabel = 'Language', onSelect, className }: AgoreLanguageSwitcherProps) {
  if (items.length < 2) return null;
  return (
    <div role="group" aria-label={ariaLabel}
      className={['inline-flex items-center gap-0.5 rounded-none border border-foreground/20 bg-card p-0.5', className].filter(Boolean).join(' ')}>
      {items.map((item) => (
        <Link key={item.value} href={item.href} prefetch={false} hrefLang={item.hrefLang ?? item.value}
          lang={item.lang ?? item.hrefLang ?? item.value}
          aria-current={item.active ? 'true' : undefined} onClick={() => onSelect?.(item.value)}
          className={['rounded-none px-2 py-1 text-[13px] leading-none font-medium transition-colors',
            item.active ? 'bg-[var(--agore-signal)] font-semibold text-[var(--agore-signal-foreground)]' : 'text-muted-foreground hover:bg-muted hover:text-foreground'].join(' ')}>
          {item.label}
        </Link>
      ))}
    </div>
  );
}
