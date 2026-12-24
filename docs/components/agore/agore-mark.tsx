import * as React from 'react';

export function AgoreMark({
  className,
  forceDark = false,
  ...props
}: React.ComponentProps<'span'> & { forceDark?: boolean }) {
  return (
    <span className={['inline-flex shrink-0', className].filter(Boolean).join(' ')} {...props}>
      <img
        src="/brand/agore-symbol.svg"
        alt="Agore"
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

export function AgoreIcon({ className, ...props }: React.ComponentProps<'img'>) {
  return <img src="/app-icon.svg" alt="Agore" className={['shrink-0', className].filter(Boolean).join(' ')} {...props} />;
}
