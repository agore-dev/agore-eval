import * as React from 'react';
import Link from 'next/link';
import { AgoreLogo } from '@/components/brand/logo';

export interface AgoreFooterLink { label: string; href: string; external?: boolean; lang?: string }
export interface AgoreFooterProps extends React.ComponentProps<'footer'> {
  productName?: string; productLabel?: string; tagline?: string; description?: string; note?: string;
  homeHref?: string; homeLabel?: string; brandLabel?: string; columns?: { title: string; links: AgoreFooterLink[] }[];
}

/** Shared Agore footer; colours come from host theme tokens. */
export function AgoreFooter({
  productName = 'Agore', productLabel, tagline, description, note, homeHref = '/', homeLabel = 'Agore home', brandLabel, columns = [], className, ...props
}: AgoreFooterProps) {
  const product =
    productLabel ??
    (productName.toLowerCase() === 'agore'
      ? null
      : productName.replace(/^agore-/i, '').toUpperCase());
  const blurb = description ?? tagline;
  return (
    <footer data-agore-footer="" className={['mt-auto border-t border-border bg-card', className].filter(Boolean).join(' ')} {...props}>
      <div className="container-page py-12 md:py-14">
        <div className="grid gap-10 lg:grid-cols-[1.1fr_2fr]">
          <div className="max-w-sm">
            <Link href={homeHref} aria-label={brandLabel ?? homeLabel} className="inline-flex items-center rounded-none transition-opacity hover:opacity-80">
              <AgoreLogo href={null} brandName={productName} brandProduct={product ?? undefined} markClassName="size-6" />
            </Link>
            {blurb ? <p className="mt-4 text-[15px] leading-7 text-muted-foreground">{blurb}</p> : null}
          </div>
          {columns.length > 0 ? (
            <div className="grid grid-cols-2 gap-8 sm:grid-cols-3">
              {columns.map((column) => (
                <div key={column.title}>
                  <h3 className="flex items-center gap-2 border-b border-border pb-3 font-mono text-[13px] font-medium tracking-[0.16em] text-muted-foreground uppercase">
                    <span className="size-1.5 shrink-0 bg-[var(--agore-signal)]" aria-hidden="true" />
                    {column.title}
                  </h3>
                  <ul className="mt-4 space-y-2.5">
                    {column.links.map((link) => (
                      <li key={`${column.title}:${link.href}:${link.label}`}>
                        {link.external ? (
                          <a href={link.href} target="_blank" rel="noreferrer" lang={link.lang} className="text-[13px] text-foreground/80 transition-colors hover:text-foreground hover:underline hover:decoration-[var(--agore-signal)] hover:decoration-2 hover:underline-offset-4">{link.label}</a>
                        ) : (
                          <Link href={link.href} lang={link.lang} className="text-[13px] text-foreground/80 transition-colors hover:text-foreground hover:underline hover:decoration-[var(--agore-signal)] hover:decoration-2 hover:underline-offset-4">{link.label}</Link>
                        )}
                      </li>
                    ))}
                  </ul>
                </div>
              ))}
            </div>
          ) : null}
        </div>
        <div className="mt-12 flex flex-col gap-2 border-t border-foreground/15 pt-6 text-[15px] text-muted-foreground sm:flex-row sm:items-center sm:justify-between">
          <p>© {new Date().getFullYear()} {productName}</p>
          {note ? <p>{note}</p> : null}
        </div>
      </div>
    </footer>
  );
}
