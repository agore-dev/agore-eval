import Link from 'next/link';
import { cn } from '@/lib/utils';

export {
  AgoreMark,
  AgoreIcon,
} from '@/components/agore/agore-mark';

/**
 * Theme-aware official Agore lockup from the Agore brand registry.
 * `brandProduct` selects `/brand/agore-<product>-lockup(-dark).svg`.
 */
export function AgoreLogo({
  brandName = 'AGORE',
  brandProduct = 'EVAL',
  className,
  sizeClassName = 'h-6 w-auto',
  href = '/',
  ariaLabel,
}: {
  brandName?: string;
  brandProduct?: string;
  className?: string;
  sizeClassName?: string;
  href?: string | null;
  ariaLabel?: string;
}) {
  const product = brandProduct?.toLowerCase();
  const suffix = product ? `-${product}` : '';
  const alt = `${brandName}${brandProduct ? ` ${brandProduct}` : ''}`;
  const dimensions = product === 'eval' ? { width: 477, height: 69 } : { width: 276, height: 69 };
  const inner = (
    <span className={cn('inline-flex shrink-0 items-center leading-none', className)}>
      <img
        className={cn('block w-auto shrink-0 dark:hidden', sizeClassName)}
        width={dimensions.width}
        height={dimensions.height}
        src={`/brand/agore${suffix}-lockup.svg`}
        alt={alt}
      />
      <img
        className={cn('hidden w-auto shrink-0 dark:block', sizeClassName)}
        width={dimensions.width}
        height={dimensions.height}
        src={`/brand/agore${suffix}-lockup-dark.svg`}
        alt={alt}
      />
    </span>
  );

  if (href === null) return inner;

  return (
    <Link
      href={href}
      aria-label={ariaLabel ?? `${alt} home`}
      className="rounded-none transition-opacity hover:opacity-80 focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-[var(--focus-ring)]"
    >
      {inner}
    </Link>
  );
}
