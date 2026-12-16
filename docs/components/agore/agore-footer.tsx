import * as React from 'react';
import Link from 'next/link';
import { AgoreIcon } from '@/components/agore/agore-mark';

export interface AgoreFooterLink { label: string; href: string; external?: boolean }
export interface AgoreFooterProps extends React.ComponentProps<'footer'> {
  productName?: string; productLabel?: string; tagline?: string; description?: string; note?: string;
  homeHref?: string; columns?: { title: string; links: AgoreFooterLink[] }[];
}

/** Shared Agore footer; colours come from host theme tokens. */
export function AgoreFooter({
  productName = 'Agore', productLabel, tagline, description, note, homeHref = '/', columns = [], className, ...props
}: AgoreFooterProps) {
  const product =
    productLabel ??
    (productName.toLowerCase() === 'agore'
      ? null
      : productName.replace(/^agore-/i, '').toUpperCase());
  const blurb = description ?? tagline;
  return (
    <footer data-agore-footer="" className={['mt-auto border-t border-border bg-muted/25', className].filter(Boolean).join(' ')} {...props}>
      <div className="container-page py-12 md:py-14">
        <div className="grid gap-10 lg:grid-cols-[1.1fr_2fr]">
          <div className="max-w-sm">
            <Link href={homeHref} aria-label="Agore home" className="inline-flex items-center gap-2.5 rounded-md transition-opacity hover:opacity-80">
              <AgoreIcon className="size-7" />
              <span className="inline-flex items-center gap-2.5">
                <span className="text-[1.25rem] leading-none font-semibold tracking-[-0.045em] -translate-y-[0.5px]">agore</span>
                {product ? (
                  <>
                    <span aria-hidden className="h-3.5 w-px bg-foreground/20" />
                    <span className="text-[0.72rem] leading-none font-bold tracking-[0.2em] translate-y-[0.5px] text-primary">{product}</span>
                  </>
                ) : null}
              </span>
            </Link>
            {blurb ? <p className="mt-4 text-sm leading-relaxed text-muted-foreground">{blurb}</p> : null}
          </div>
          {columns.length > 0 ? (
            <div className="grid grid-cols-2 gap-8 sm:grid-cols-4">
              {columns.map((column) => (
                <div key={column.title}>
                  <h3 className="font-mono text-[10px] font-medium tracking-[0.16em] text-muted-foreground uppercase">{column.title}</h3>
                  <ul className="mt-4 space-y-2.5">
                    {column.links.map((link) => (
                      <li key={`${column.title}:${link.href}:${link.label}`}>
                        {link.external ? (
                          <a href={link.href} target="_blank" rel="noreferrer" className="text-[13px] text-foreground/70 transition-colors hover:text-foreground">{link.label}</a>
                        ) : (
                          <Link href={link.href} className="text-[13px] text-foreground/70 transition-colors hover:text-foreground">{link.label}</Link>
                        )}
                      </li>
                    ))}
                  </ul>
                </div>
              ))}
            </div>
          ) : null}
        </div>
        <div className="mt-12 flex flex-col gap-2 border-t border-border pt-6 text-[12px] text-muted-foreground sm:flex-row sm:items-center sm:justify-between">
          <p>© {new Date().getFullYear()} {productName}</p>
          {note ? <p>{note}</p> : null}
        </div>
      </div>
    </footer>
  );
}
