import * as React from 'react';
import Link from 'next/link';
import { AgoreIcon } from '@/components/ui/agore-mark';

export interface AgoreFooterLink {
  label: string;
  href: string;
  external?: boolean;
}

export interface AgoreFooterProps extends React.ComponentProps<'footer'> {
  productName?: string;
  tagline?: string;
  columns?: { title: string; links: AgoreFooterLink[] }[];
  note?: string;
}

/**
 * Shared Agore footer.
 *
 * Every colour comes from host theme tokens (`--primary`, `--background`,
 * `--border`, `--muted-foreground`); the component never hard-codes a brand
 * colour. The consuming site decides whether `--primary` is mint (skill) or
 * periwinkle (eval).
 *
 * Route knowledge stays out: the consumer passes its own link columns, so the
 * same source works for `/en/skill`, `/zh/skill`, `/en/eval`, and future sites.
 */
export function AgoreFooter({
  productName = 'Agore',
  tagline = 'Open-source ecosystem for agentic AI.',
  columns = [],
  note,
  className,
  ...props
}: AgoreFooterProps) {
  return (
    <footer
      data-agore-footer=""
      className={['border-t border-border bg-background', className].filter(Boolean).join(' ')}
      {...props}
    >
      <div className="mx-auto w-full max-w-6xl px-6 py-10">
        <div className="rounded-[13.37px] bg-primary px-6 py-5 text-primary-foreground">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div className="flex items-center gap-3">
              <AgoreIcon className="size-9 shrink-0 shadow-xs" />
              <div>
                <p className="inline-flex items-center gap-2">
                  <span className="text-base leading-none font-semibold tracking-[-0.045em] -translate-y-[0.5px]">
                    agore
                  </span>
                  {productName && productName.toLowerCase().startsWith('agore-') ? (
                    <>
                      <span aria-hidden className="h-3 w-px bg-current opacity-30" />
                      <span className="text-[11px] leading-none font-bold tracking-[0.2em] uppercase translate-y-[0.5px]">
                        {productName.slice('agore-'.length)}
                      </span>
                    </>
                  ) : null}
                </p>
                <p className="mt-1 text-xs opacity-85">{tagline}</p>
              </div>
            </div>
            <p className="text-xs opacity-80">{note ?? 'Built with the shared Agore UI registry.'}</p>
          </div>
        </div>

        {columns.length > 0 ? (
          <div className="mt-8 grid grid-cols-2 gap-8 sm:grid-cols-4">
            {columns.map((column) => (
              <div key={column.title}>
                <p className="text-xs font-semibold text-foreground">{column.title}</p>
                <ul className="mt-3 space-y-2">
                  {column.links.map((link) => (
                    <li key={`${column.title}:${link.href}`}>
                      {link.external ? (
                        <a
                          href={link.href}
                          className="text-xs text-muted-foreground transition-colors hover:text-foreground"
                          rel="noreferrer"
                          target="_blank"
                        >
                          {link.label}
                        </a>
                      ) : (
                        <Link
                          href={link.href}
                          className="text-xs text-muted-foreground transition-colors hover:text-foreground"
                        >
                          {link.label}
                        </Link>
                      )}
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </div>
        ) : null}
      </div>
    </footer>
  );
}
