import * as React from 'react';

/**
 * The Agore mark: one mint stroke, one periwinkle stroke and a dot.
 *
 * The stroke colours are fixed brand constants: every Agore site renders the
 * same mark, and projects are told apart by the wordmark text next to it,
 * never by recolouring the symbol.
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
        stroke="#68E0B4"
        strokeWidth="13"
        strokeLinecap="round"
      />
      <path
        d="M56 43 L79 75"
        fill="none"
        stroke="#8A8FF0"
        strokeWidth="13"
        strokeLinecap="round"
      />
      <circle cx="49" cy="76" r="7.5" className="fill-foreground" />
      <circle cx="22" cy="74" r="2.8" fill="#68E0B4" />
    </svg>
  );
}
