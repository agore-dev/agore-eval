import * as React from 'react';

/**
 * The Agore mark: one mint stroke, one periwinkle stroke and a dot.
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

/**
 * Official rounded-square Agore App Icon (matches artwork/app-icon.svg).
 */
export function AgoreIcon({ className, ...props }: React.ComponentProps<'svg'>) {
  return (
    <svg
      viewBox="0 0 1024 1024"
      role="img"
      aria-label="Agore"
      className={['shrink-0', className].filter(Boolean).join(' ')}
      {...props}
    >
      <rect width="1024" height="1024" rx="220" fill="#111318" />
      <rect
        x="16"
        y="16"
        width="992"
        height="992"
        rx="204"
        fill="none"
        stroke="rgba(255,255,255,0.12)"
        strokeWidth="32"
      />
      <g transform="translate(150 150) scale(7.24)">
        <path
          d="M22 74 L48 22"
          fill="none"
          stroke="#68E0B4"
          strokeWidth="15"
          strokeLinecap="round"
        />
        <path
          d="M56 43 L79 75"
          fill="none"
          stroke="#8A8FF0"
          strokeWidth="15"
          strokeLinecap="round"
        />
        <circle cx="49" cy="76" r="7.5" fill="#F7F7F2" />
        <circle cx="22" cy="74" r="2.8" fill="#F7F7F2" />
      </g>
    </svg>
  );
}
