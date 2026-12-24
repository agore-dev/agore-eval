'use client';

import * as React from 'react';
import Link from 'next/link';
import { ArrowUpRight, Menu, X } from 'lucide-react';
import { AgoreLogo } from '@/components/brand/logo';

export interface AgoreHeaderNavItem { label: string; href: string; active?: boolean }
export interface AgoreHeaderCta { label: string; href: string; external?: boolean }
export interface AgoreHeaderProduct { label: string; className?: string }
export interface AgoreHeaderProps {
  homeHref?: string; brandName?: string; product?: AgoreHeaderProduct; brandLabel?: string;
  navLabel?: string; navItems?: AgoreHeaderNavItem[]; navContent?: React.ReactNode; actions?: React.ReactNode;
  cta?: AgoreHeaderCta | React.ReactNode | null; menuLabel?: string;
  closeMenuLabel?: string; closeLabel?: string; menuDialogLabel?: string;
  children?: React.ReactNode; mobileFooter?: React.ReactNode; className?: string;
}

/** Props-driven Agore header with scroll styling and a modal mobile panel. */
export function AgoreHeader({
  homeHref = '/', brandName = 'AGORE', product, brandLabel = 'Agore home',
  navLabel = 'Main', navItems = [], navContent, actions, cta, menuLabel = 'Open menu',
  closeMenuLabel = 'Close menu', closeLabel, menuDialogLabel = 'Site menu',
  children, mobileFooter, className,
}: AgoreHeaderProps) {
  const [scrolled, setScrolled] = React.useState(false);
  const [open, setOpen] = React.useState(false);
  const headerRef = React.useRef<HTMLElement>(null);
  const barRef = React.useRef<HTMLDivElement>(null);
  const triggerRef = React.useRef<HTMLButtonElement>(null);
  const drawerRef = React.useRef<HTMLElement>(null);
  const closeRef = React.useRef<HTMLButtonElement>(null);
  const previouslyFocusedRef = React.useRef<HTMLElement | null>(null);

  React.useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 8);
    onScroll();
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, []);

  React.useEffect(() => {
    if (!open) return;
    const previous = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    return () => {
      document.body.style.overflow = previous;
    };
  }, [open]);

  React.useEffect(() => {
    if (!open) return;
    const drawer = drawerRef.current;
    const header = headerRef.current;
    if (!drawer || !header) return;

    const active = document.activeElement;
    previouslyFocusedRef.current =
      triggerRef.current ?? (active instanceof HTMLElement && active !== document.body ? active : null);

    const inerted: Array<{ el: HTMLElement; hadInert: boolean; ariaHidden: string | null }> = [];
    const makeInert = (el: Element | null) => {
      if (!(el instanceof HTMLElement)) return;
      if (el === drawer || el.contains(drawer) || drawer.contains(el)) return;
      if (inerted.some((item) => item.el === el)) return;
      inerted.push({ el, hadInert: el.hasAttribute('inert'), ariaHidden: el.getAttribute('aria-hidden') });
      el.setAttribute('inert', '');
      el.setAttribute('aria-hidden', 'true');
    };

    makeInert(barRef.current);
    const root = header.parentElement;
    if (root) {
      for (const child of Array.from(root.children)) {
        if (child !== header) makeInert(child);
      }
    }
    for (const child of Array.from(document.body.children)) {
      if (child === root || child.contains(header)) continue;
      if (['SCRIPT', 'STYLE', 'NOSCRIPT'].includes(child.tagName)) continue;
      makeInert(child);
    }
    document.querySelectorAll('main, footer').forEach((el) => makeInert(el));

    const getFocusable = () =>
      Array.from(
        drawer.querySelectorAll<HTMLElement>(
          'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
        ),
      ).filter((el) => el.getClientRects().length > 0 && el.getAttribute('aria-hidden') !== 'true');

    const focusInside = () => {
      const target = closeRef.current ?? getFocusable()[0] ?? drawer;
      target.focus();
    };
    focusInside();

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        setOpen(false);
        return;
      }
      if (event.key !== 'Tab') return;
      const focusables = getFocusable();
      if (focusables.length === 0) {
        event.preventDefault();
        drawer.focus();
        return;
      }
      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      const current = document.activeElement;
      if (event.shiftKey) {
        if (current === first || !drawer.contains(current)) {
          event.preventDefault();
          last.focus();
        }
      } else if (current === last || !drawer.contains(current)) {
        event.preventDefault();
        first.focus();
      }
    };
    const onFocusIn = (event: FocusEvent) => {
      if (event.target instanceof Node && !drawer.contains(event.target)) {
        focusInside();
      }
    };

    document.addEventListener('keydown', onKeyDown);
    document.addEventListener('focusin', onFocusIn);

    return () => {
      document.removeEventListener('keydown', onKeyDown);
      document.removeEventListener('focusin', onFocusIn);
      for (const item of inerted.reverse()) {
        if (!item.hadInert) item.el.removeAttribute('inert');
        if (item.ariaHidden === null) item.el.removeAttribute('aria-hidden');
        else item.el.setAttribute('aria-hidden', item.ariaHidden);
      }
      const previous = previouslyFocusedRef.current;
      if (previous instanceof HTMLElement && document.contains(previous)) previous.focus();
    };
  }, [open]);

  const brand = (
    <AgoreLogo
      href={null}
      brandName={brandName}
      brandProduct={product?.label}
      brandProductClassName={product?.className}
      markClassName="size-6"
      className="translate-y-px"
    />
  );

  const desktopCta = cta && React.isValidElement(cta) ? cta : cta ? (
    <Link href={(cta as AgoreHeaderCta).href}
      {...((cta as AgoreHeaderCta).external ? { target: '_blank', rel: 'noreferrer' } : {})}
      className="hidden h-8 items-center justify-center gap-1.5 rounded-none border border-foreground/15 bg-primary px-4 text-[15px] font-medium whitespace-nowrap text-primary-foreground shadow-[0_1px_2px_rgba(17,19,24,0.08)] transition-colors hover:bg-primary/90 active:translate-y-px sm:inline-flex">
      {(cta as AgoreHeaderCta).label}<ArrowUpRight className="size-3.5" />
    </Link>
  ) : null;

  return (
    <header ref={headerRef} className={['sticky top-0 z-50 border-b transition-[background-color,border-color,backdrop-filter] duration-300',
      scrolled ? 'sticky-nav border-border' : 'border-transparent bg-background/0', className].filter(Boolean).join(' ')}>
      <div ref={barRef} className="container-page flex min-h-16 flex-wrap items-center justify-between gap-x-4 gap-y-2 py-2">
        <div className="flex flex-wrap items-center gap-7">
          <Link href={homeHref} aria-label={brandLabel}
            className="inline-flex items-center rounded-none transition-opacity hover:opacity-80">
            {brand}
          </Link>
          {navContent || navItems.length > 0 ? (
            <nav className="hidden items-center gap-1 md:flex" aria-label={navLabel}>
              {navContent}
              {navItems.map((item) => (
                <Link key={item.href} href={item.href} aria-current={item.active ? 'page' : undefined}
                  className={item.active
                    ? 'rounded-none border border-[var(--agore-signal)] bg-[var(--agore-signal)] px-3 py-1.5 text-[15px] font-semibold text-[var(--agore-signal-foreground)] transition-colors'
                    : 'rounded-none border border-transparent px-3 py-1.5 text-[15px] font-medium text-muted-foreground transition-colors hover:border-foreground/15 hover:bg-muted/60 hover:text-foreground'}>
                  {item.label}
                </Link>
              ))}
            </nav>
          ) : null}
        </div>
        <div className="ml-auto flex flex-wrap items-center justify-end gap-1.5">
          {actions}
          {desktopCta}
          <button ref={triggerRef} type="button" onClick={() => setOpen(true)} aria-label={menuLabel} aria-expanded={open} aria-controls="agore-mobile-menu" aria-haspopup="dialog"
            className="inline-flex size-8 items-center justify-center rounded-none border border-transparent text-muted-foreground transition-colors hover:border-foreground/15 hover:bg-muted hover:text-foreground md:hidden">
            <Menu className="size-4" />
          </button>
        </div>
      </div>

      {open ? (
        <div className="fixed inset-0 z-50 md:hidden">
          <div aria-hidden="true" onClick={() => setOpen(false)} className="absolute inset-0 bg-foreground/40 backdrop-blur-sm" />
          <aside ref={drawerRef} id="agore-mobile-menu" role="dialog" aria-modal="true" aria-label={menuDialogLabel} tabIndex={-1}
            className="absolute inset-y-0 right-0 flex w-[86%] max-w-sm flex-col border-l border-border bg-background shadow-2xl">
            <div className="flex h-16 shrink-0 items-center justify-between border-b border-border px-4">
              <Link href={homeHref} aria-label={brandLabel} onClick={() => setOpen(false)} className="inline-flex items-center rounded-none">{brand}</Link>
              <button ref={closeRef} type="button" onClick={() => setOpen(false)} aria-label={closeLabel ?? closeMenuLabel}
                className="inline-flex size-8 items-center justify-center rounded-none border border-transparent text-muted-foreground transition-colors hover:border-foreground/15 hover:bg-muted hover:text-foreground">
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
                        ? 'rounded-none border border-[var(--agore-signal)] bg-[var(--agore-signal)] px-3 py-2.5 text-[15px] font-semibold text-[var(--agore-signal-foreground)] transition-colors'
                        : 'rounded-none border border-transparent px-3 py-2.5 text-[15px] font-medium text-foreground/85 transition-colors hover:border-foreground/15 hover:bg-muted'}>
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
