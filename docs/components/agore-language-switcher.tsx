'use client';

import Link from 'next/link';

export interface AgoreLanguageItem {
  /** Locale value, for example `en`. */
  value: string;
  /** Short display label, for example `EN`. */
  label: string;
  /** Target URL for this locale. */
  href: string;
  /** Optional hreflang override. Defaults to `value`. */
  hrefLang?: string;
  active?: boolean;
}

export interface AgoreLanguageSwitcherProps {
  items: AgoreLanguageItem[];
  /** Accessible label for the group. */
  ariaLabel?: string;
  /** Optional callback, for example to persist the choice in a cookie. */
  onSelect?: (value: string) => void;
  className?: string;
}

/**
 * Locale switcher pill shared by all Agore sites. It renders nothing when a
 * site has fewer than two locales, so single-language sites can mount it
 * unconditionally.
 */
export function AgoreLanguageSwitcher({
  items,
  ariaLabel = 'Language',
  onSelect,
  className,
}: AgoreLanguageSwitcherProps) {
  if (items.length < 2) return null;

  return (
    <div
      role="group"
      aria-label={ariaLabel}
      className={[
        'inline-flex items-center gap-0.5 rounded-full border border-border bg-card/60 p-0.5',
        className,
      ]
        .filter(Boolean)
        .join(' ')}
    >
      {items.map((item) => (
        <Link
          key={item.value}
          href={item.href}
          hrefLang={item.hrefLang ?? item.value}
          aria-current={item.active ? 'true' : undefined}
          onClick={() => onSelect?.(item.value)}
          className={[
            'rounded-full px-2 py-1 text-[10px] font-medium leading-none transition-colors',
            item.active
              ? 'bg-muted text-foreground'
              : 'text-muted-foreground hover:text-foreground',
          ].join(' ')}
        >
          {item.label}
        </Link>
      ))}
    </div>
  );
}
