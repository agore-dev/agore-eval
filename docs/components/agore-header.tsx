'use client';

import * as React from 'react';
import Link from 'next/link';
import { ArrowUpRight, Menu, X } from 'lucide-react';
import { AgoreMark } from '@/components/ui/agore-mark';

export interface AgoreHeaderNavItem {
  label: string;
  href: string;
  active?: boolean;
}

export interface AgoreHeaderCta {
  label: string;
  href: string;
  external?: boolean;
}

export interface AgoreHeaderProps {
  /** Where the mark and wordmark link to. */
  homeHref?: string;
  /** Wordmark text. Defaults to the ecosystem name. */
  brandName?: string;
  /** Product name rendered after the wordmark, e.g. `SKILL`. */
  brandProduct?: string;
  /** Class for the product label, typically the project accent colour. */
  brandProductClassName?: string;
  /** Accessible label for the home link. */
  brandLabel?: string;
  /** Accessible label for the primary navigation. */
  navLabel?: string;
  navItems?: AgoreHeaderNavItem[];
  /** Site-specific controls such as a language switcher or theme toggle. */
  actions?: React.ReactNode;
  /** Primary action shown on desktop: a link model or a ready-made node. */
  cta?: AgoreHeaderCta | React.ReactNode | null;
  /** Accessible label for the mobile menu trigger. */
  menuLabel?: string;
  /** Mobile-only extra content, for example a list of project sites. */
  children?: React.ReactNode;
  /** Mobile-only footer content. */
  mobileFooter?: React.ReactNode;
  className?: string;
}

/**
 * Props-driven Agore header.
 *
 * It owns layout, scroll styling and the mobile panel, but no route or i18n
 * knowledge: the consuming site passes its nav items, actions and mobile
 * extras. Routes are Next.js links so every Agore site can share the shell.
 */
export function AgoreHeader({
  homeHref = '/',
  brandName = 'agore',
  brandProduct,
  brandProductClassName,
  brandLabel = 'Agore home',
  navLabel = 'Main',
  navItems = [],
  actions,
  cta,
  menuLabel = 'Open menu',
  children,
  mobileFooter,
  className,
}: AgoreHeaderProps) {
  const [scrolled, setScrolled] = React.useState(false);
  const [open, setOpen] = React.useState(false);

  React.useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 8);
    onScroll();
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, []);

  React.useEffect(() => {
    if (!open) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false);
    };
    const previous = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    window.addEventListener('keydown', onKeyDown);
    return () => {
      document.body.style.overflow = previous;
      window.removeEventListener('keydown', onKeyDown);
    };
  }, [open]);

  const brand = (
    <span className="inline-flex items-center gap-2.5">
      <AgoreMark className="size-7 translate-y-1" />
      <span className="inline-flex items-baseline gap-2.5">
        <span className="text-[1.42rem] leading-none font-semibold tracking-[-0.055em]">
          {brandName}
        </span>
        {brandProduct ? (
          <>
            <span
              aria-hidden
              className="h-3 w-px self-center translate-y-1 bg-foreground/25"
            />
            <span
              className={[
                'text-[0.72rem] leading-none font-bold tracking-[0.22em]',
                brandProductClassName ?? 'text-muted-foreground',
              ].join(' ')}
            >
              {brandProduct}
            </span>
          </>
        ) : null}
      </span>
    </span>
  );

  return (
    <header
      className={[
        'sticky top-0 z-50 border-b transition-[background-color,border-color,backdrop-filter] duration-300',
        scrolled ? 'sticky-nav border-border/80' : 'border-transparent bg-background/0',
        className,
      ]
        .filter(Boolean)
        .join(' ')}
    >
      <div className="container-page flex h-16 items-center justify-between gap-4">
        <div className="flex items-center gap-7">
          <Link
            href={homeHref}
            aria-label={brandLabel}
            className="rounded-md transition-opacity hover:opacity-80 focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring"
          >
            {brand}
          </Link>
          {navItems.length > 0 ? (
            <nav className="hidden items-center gap-1 md:flex" aria-label={navLabel}>
              {navItems.map((item) =>
                item.active ? (
                  <Link
                    key={item.href}
                    href={item.href}
                    aria-current="page"
                    className="rounded-full bg-muted px-3 py-1.5 text-[0.8125rem] font-medium text-foreground transition-colors"
                  >
                    {item.label}
                  </Link>
                ) : (
                  <Link
                    key={item.href}
                    href={item.href}
                    className="rounded-full px-3 py-1.5 text-[0.8125rem] font-medium text-muted-foreground transition-colors hover:bg-muted/60 hover:text-foreground"
                  >
                    {item.label}
                  </Link>
                ),
              )}
            </nav>
          ) : null}
        </div>

        <div className="flex items-center gap-1.5">
          {actions}
          {cta && React.isValidElement(cta)
            ? cta
            : cta
              ? (
                  <Link
                    href={(cta as AgoreHeaderCta).href}
                    {...((cta as AgoreHeaderCta).external
                      ? { target: '_blank', rel: 'noreferrer' }
                      : {})}
                    className="hidden h-8 items-center justify-center gap-1.5 rounded-full bg-primary px-4 text-[0.8125rem] font-medium whitespace-nowrap text-primary-foreground shadow-sm transition-colors hover:bg-primary/90 sm:inline-flex"
                  >
                    {(cta as AgoreHeaderCta).label}
                    <ArrowUpRight className="size-3.5" />
                  </Link>
                )
              : null}
          <button
            type="button"
            onClick={() => setOpen(true)}
            aria-label={menuLabel}
            aria-expanded={open}
            className="inline-flex size-8 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground md:hidden"
          >
            <Menu className="size-4" />
          </button>
        </div>
      </div>

      {open ? (
        <div className="fixed inset-0 z-50 md:hidden">
          <button
            type="button"
            aria-label="Close menu"
            onClick={() => setOpen(false)}
            className="absolute inset-0 bg-foreground/40 backdrop-blur-sm"
          />
          <aside className="absolute inset-y-0 right-0 flex w-[86%] max-w-sm flex-col border-l border-border bg-background shadow-2xl">
            <div className="flex h-16 shrink-0 items-center justify-between border-b border-border px-4">
              <Link
                href={homeHref}
                aria-label={brandLabel}
                onClick={() => setOpen(false)}
              >
                {brand}
              </Link>
              <button
                type="button"
                onClick={() => setOpen(false)}
                aria-label="Close menu"
                className="inline-flex size-8 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
              >
                <X className="size-4" />
              </button>
            </div>
            <div className="flex flex-1 flex-col overflow-y-auto">
              {navItems.length > 0 ? (
                <nav className="flex flex-col gap-1 px-4 pt-4" aria-label={navLabel}>
                  {navItems.map((item) => (
                    <Link
                      key={item.href}
                      href={item.href}
                      onClick={() => setOpen(false)}
                      aria-current={item.active ? 'page' : undefined}
                      className="rounded-lg px-3 py-2.5 text-sm font-medium text-foreground/85 transition-colors hover:bg-muted"
                    >
                      {item.label}
                    </Link>
                  ))}
                </nav>
              ) : null}
              {children ? <div className="mx-4 mt-2 border-t border-border pt-4">{children}</div> : null}
            </div>
            {mobileFooter ? <div className="mt-auto border-t border-border p-4">{mobileFooter}</div> : null}
          </aside>
        </div>
      ) : null}
    </header>
  );
}
