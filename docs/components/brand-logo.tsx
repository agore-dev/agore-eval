import { AgoreIcon } from '@/components/ui/agore-mark';

/**
 * Unified Icon + HTML text brand lockup for docs navigation.
 * All elements sit on one optical center axis.
 */
export function BrandLogo() {
  return (
    <span className="inline-flex items-center gap-2">
      <AgoreIcon className="size-6" />
      <span className="inline-flex items-center gap-2">
        <span className="text-[1.125rem] leading-none font-semibold tracking-[-0.045em] -translate-y-[0.5px]">
          agore
        </span>
        <span aria-hidden className="h-3.5 w-px bg-foreground/20" />
        <span className="text-[0.7rem] leading-none font-bold tracking-[0.2em] text-brand-periwinkle translate-y-[0.5px]">
          EVAL
        </span>
      </span>
    </span>
  );
}
