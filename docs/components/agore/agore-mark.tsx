import * as React from 'react';

/**
 * Theme-aware Agore symbol from the official Agore brand registry.
 * The wrapper owns the accessible name so both theme variants expose the same label.
 */
export function AgoreMark({
  className,
  forceDark = false,
  label = 'Agore',
  ...props
}: React.ComponentProps<'span'> & { forceDark?: boolean; label?: string }) {
  return (
    <span
      role="img"
      aria-label={label}
      className={['inline-flex shrink-0', className].filter(Boolean).join(' ')}
      {...props}
    >
      <img
        src="/brand/agore-symbol.svg"
        alt=""
        aria-hidden="true"
        className={`h-full w-full ${forceDark ? 'hidden' : 'block dark:hidden'}`}
      />
      <img
        src="/brand/agore-symbol-dark.svg"
        alt=""
        aria-hidden="true"
        className={`h-full w-full ${forceDark ? 'block' : 'hidden dark:block'}`}
      />
    </span>
  );
}

/** Official Agore app icon from the brand registry. */
export function AgoreIcon({ className, alt = 'Agore', ...props }: React.ComponentProps<'img'>) {
  return (
    <img
      src="/app-icon.svg"
      alt={alt}
      className={['shrink-0', className].filter(Boolean).join(' ')}
      {...props}
    />
  );
}
