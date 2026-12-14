import { AgoreMark } from '@/components/ui/agore-mark';

/**
 * Navbar lockup: the standard Agore mark + agore + separator + project name
 * in its accent. The mark is never recoloured; projects are told apart by
 * the text alone.
 */
export function BrandLogo() {
  return (
    <span className="inline-flex items-center gap-2">
      <AgoreMark className="size-5 translate-y-px" />
      <span className="inline-flex items-baseline gap-2">
        <span className="text-[15px] leading-none font-semibold tracking-tight">agore</span>
        <span aria-hidden className="h-3 w-px self-center translate-y-px bg-foreground/25" />
        <span className="text-[11px] leading-none font-bold tracking-[0.22em] text-brand-periwinkle">
          EVAL
        </span>
      </span>
    </span>
  );
}
