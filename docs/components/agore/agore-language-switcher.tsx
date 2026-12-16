'use client';

import Link from 'next/link';

export interface AgoreLanguageItem {
  value: string; label: string; href: string; hrefLang?: string; active?: boolean;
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
      className={['inline-flex items-center gap-0.5 rounded-full border border-border bg-card/60 p-0.5', className].filter(Boolean).join(' ')}>
      {items.map((item) => (
        <Link key={item.value} href={item.href} hrefLang={item.hrefLang ?? item.value}
          aria-current={item.active ? 'true' : undefined} onClick={() => onSelect?.(item.value)}
          className={['rounded-full px-2 py-1 text-[10px] leading-none font-medium transition-colors',
            item.active ? 'bg-muted text-foreground' : 'text-muted-foreground hover:text-foreground'].join(' ')}>
          {item.label}
        </Link>
      ))}
    </div>
  );
}
