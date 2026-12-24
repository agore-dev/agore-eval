'use client';

import * as React from 'react';
import { createPortal } from 'react-dom';
import Link from 'next/link';
import { ArrowUpRight, Menu, X } from 'lucide-react';
import { AgoreLogo } from '@/components/agore/agore-logo';
import { activateModalDialog } from '@/components/agore/modal-behavior';

export interface AgoreHeaderNavItem { label: string; href: string; active?: boolean }
export interface AgoreHeaderCta { label: string; href: string; external?: boolean }
export interface AgoreHeaderProps {
  homeHref?: string; brandProduct?: string; brandLabel?: string;
  navLabel?: string; navItems?: AgoreHeaderNavItem[]; actions?: React.ReactNode;
  cta?: AgoreHeaderCta | React.ReactNode | null; menuLabel?: string;
  closeMenuLabel?: string; menuDialogLabel?: string;
  children?: React.ReactNode; mobileFooter?: React.ReactNode; className?: string;
}

/** Props-driven Agore header with scroll styling and a modal mobile drawer. */
export function AgoreHeader({
  homeHref = '/', brandProduct = 'EVAL', brandLabel = 'Agore Eval home',
  navLabel = 'Main', navItems = [], actions, cta, menuLabel = 'Open menu',
  closeMenuLabel = 'Close menu', menuDialogLabel = 'Navigation menu',
  children, mobileFooter, className,
}: AgoreHeaderProps) {
  const [scrolled, setScrolled] = React.useState(false);
  const [open, setOpen] = React.useState(false);
  const triggerRef = React.useRef<HTMLButtonElement>(null);
  const closeRef = React.useRef<HTMLButtonElement>(null);
  const dialogRef = React.useRef<HTMLDivElement>(null);

  React.useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 8);
    onScroll();
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, []);

  React.useEffect(() => {
    const mediaQuery = window.matchMedia('(min-width: 768px)');
    const onChange = () => {
      if (mediaQuery.matches) setOpen(false);
    };
    mediaQuery.addEventListener('change', onChange);
    return () => mediaQuery.removeEventListener('change', onChange);
  }, []);

  React.useEffect(() => {
    if (!open) return;
    const dialog = dialogRef.current;
    if (!dialog) return;
    let cleanup: (() => void) | undefined;
    const raf = requestAnimationFrame(() => {
      cleanup = activateModalDialog({
        container: dialog,
        onClose: () => setOpen(false),
        initialFocus: closeRef.current,
        returnFocus: triggerRef.current,
        ariaLabel: menuDialogLabel,
      });
    });
    return () => {
      cancelAnimationFrame(raf);
      cleanup?.();
    };
  }, [open, menuDialogLabel]);

  const brand = (
    <AgoreLogo
      brandProduct={brandProduct}
      href={null}
      sizeClassName="h-[16px] w-auto min-[380px]:h-[20px] sm:h-[24px] md:h-[28px]"
    />
  );

  const desktopCta = cta && React.isValidElement(cta) ? cta : cta ? (
    <Link href={(cta as AgoreHeaderCta).href}
      {...((cta as AgoreHeaderCta).external ? { target: '_blank', rel: 'noreferrer' } : {})}
      className="hidden h-9 items-center justify-center gap-1.5 rounded-none border border-foreground/15 bg-primary px-4 text-[15px] font-medium whitespace-nowrap text-primary-foreground shadow-[0_1px_2px_rgba(17,19,24,0.08)] transition-[transform,box-shadow,background-color] hover:-translate-y-px hover:bg-primary/90 hover:shadow-[0_6px_16px_-10px_rgba(17,19,24,0.35)] active:translate-y-0 active:shadow-[0_1px_2px_rgba(17,19,24,0.08)] sm:inline-flex">
      {(cta as AgoreHeaderCta).label}<ArrowUpRight className="size-3.5" />
    </Link>
  ) : null;

  const drawer = open && typeof document !== 'undefined'
    ? createPortal(
        <div className="fixed inset-0 z-50 md:hidden">
          <div
            role="presentation"
            aria-hidden="true"
            onClick={() => setOpen(false)}
            className="absolute inset-0 bg-foreground/40 backdrop-blur-sm"
          />
          <div
            ref={dialogRef}
            id="agore-mobile-menu"
            role="dialog"
            aria-modal="true"
            aria-label={menuDialogLabel}
            className="absolute inset-y-0 right-0 flex w-[86%] max-w-sm flex-col border-l border-border bg-background shadow-2xl"
          >
            <div className="flex h-16 shrink-0 items-center justify-between border-b border-border px-4">
              <Link href={homeHref} aria-label={brandLabel} onClick={() => setOpen(false)}>{brand}</Link>
              <button
                ref={closeRef}
                type="button"
                onClick={() => setOpen(false)}
                aria-label={closeMenuLabel}
                className="inline-flex size-8 shrink-0 items-center justify-center rounded-none border border-transparent text-muted-foreground transition-colors hover:border-foreground/15 hover:bg-muted hover:text-foreground"
              >
                <X className="size-4" />
              </button>
            </div>
            <div className="flex flex-1 flex-col overflow-y-auto">
              {navItems.length > 0 ? (
                <nav className="flex flex-col gap-1 px-4 pt-4" aria-label={navLabel}>
                  {navItems.map((item) => (
                    <Link key={item.href} href={item.href} onClick={() => setOpen(false)}
                      aria-current={item.active ? 'page' : undefined}
                      className={item.active
                        ? 'rounded-none border border-brand-periwinkle bg-brand-periwinkle-soft px-3 py-2.5 text-[15px] font-semibold text-brand-periwinkle-ink transition-colors'
                        : 'rounded-none border border-transparent px-3 py-2.5 text-[15px] font-medium text-foreground/85 transition-colors hover:border-foreground/15 hover:bg-muted'}>
                      {item.label}
                    </Link>
                  ))}
                </nav>
              ) : null}
              {children ? <div className="mx-4 mt-2 border-t border-border pt-4">{children}</div> : null}
            </div>
            {mobileFooter ? <div className="mt-auto border-t border-border p-4">{mobileFooter}</div> : null}
          </div>
        </div>,
        document.body,
      )
    : null;

  return (
    <header className={['sticky top-0 z-50 border-b transition-[background-color,border-color,backdrop-filter] duration-300',
      scrolled ? 'sticky-nav border-border' : 'border-transparent bg-background/0', className].filter(Boolean).join(' ')}>
      <div className="container-page flex h-16 items-center justify-between gap-2 md:gap-4">
        <div className="flex items-center gap-7">
          <Link href={homeHref} aria-label={brandLabel}
            className="shrink-0 rounded-none transition-opacity hover:opacity-80 focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-[var(--focus-ring)]">
            {brand}
          </Link>
          {navItems.length > 0 ? (
            <nav className="hidden items-center gap-1 md:flex" aria-label={navLabel}>
              {navItems.map((item) => (
                <Link key={item.href} href={item.href} aria-current={item.active ? 'page' : undefined}
                  className={item.active
                    ? 'rounded-none border border-brand-periwinkle bg-brand-periwinkle-soft px-3 py-1.5 text-[15px] font-semibold text-brand-periwinkle-ink transition-colors'
                    : 'rounded-none border border-transparent px-3 py-1.5 text-[15px] font-medium text-muted-foreground transition-colors hover:border-foreground/15 hover:bg-muted/60 hover:text-foreground'}>
                  {item.label}
                </Link>
              ))}
            </nav>
          ) : null}
        </div>
        <div className="flex shrink-0 items-center gap-0.5 sm:gap-1.5">
          {actions}
          {desktopCta}
          <button
            ref={triggerRef}
            type="button"
            onClick={() => setOpen(true)}
            aria-label={menuLabel}
            aria-expanded={open}
            aria-controls="agore-mobile-menu"
            aria-haspopup="dialog"
            className="inline-flex size-8 shrink-0 items-center justify-center rounded-none border border-transparent text-muted-foreground transition-colors hover:border-foreground/15 hover:bg-muted hover:text-foreground md:hidden"
          >
            <Menu className="size-4" />
          </button>
        </div>
      </div>
      {drawer}
    </header>
  );
}
