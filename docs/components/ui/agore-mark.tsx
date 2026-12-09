import * as React from 'react';

/**
 * The Agore mark: one mint stroke, one periwinkle stroke and a dot.
 *
 * Kept dependency-free on purpose: this is the smallest useful registry item
 * and the one every other Agore component can build on. The colours are read
 * from the host's brand tokens, so skill (mint) and eval (periwinkle) both
 * inherit their accent without shipping a second copy of the palette.
 */
export function AgoreMark({ className, ...props }: React.ComponentProps<'svg'>) {
  return (
    <svg
      viewBox="0 0 100 100"
      role="img"
      aria-label="Agore"
      className={['shrink-0', className].filter(Boolean).join(' ')}
      {...props}
    >
      <path
        d="M22 74 L48 22"
        fill="none"
        stroke="var(--brand-mint)"
        strokeWidth="13"
        strokeLinecap="round"
      />
      <path
        d="M56 43 L79 75"
        fill="none"
        stroke="var(--brand-periwinkle)"
        strokeWidth="13"
        strokeLinecap="round"
      />
      <circle cx="49" cy="76" r="7.5" className="fill-foreground" />
      <circle cx="22" cy="74" r="2.8" className="fill-brand-mint" />
    </svg>
  );
}
