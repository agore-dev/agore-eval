import type { CSSProperties } from 'react';
import { AgoreMark } from '@/components/ui/agore-mark';

/**
 * Agore brand mark. The registry `AgoreMark` reads the host brand tokens
 * (`--brand-mint`, `--brand-periwinkle`) and `foreground`, so the same source
 * renders in each site's accent. `strokes` tints the mark with one project
 * accent, which the ecosystem menu uses for single-colour entries.
 */
export function BrandSymbol({
  className,
  strokes,
}: {
  className?: string;
  strokes?: [string, string];
}) {
  if (!strokes) return <AgoreMark className={className} />;

  return (
    <span
      className={className}
      style={
        {
          '--brand-mint': strokes[0],
          '--brand-periwinkle': strokes[1],
        } as CSSProperties
      }
    >
      <AgoreMark className="size-full" />
    </span>
  );
}

/** Navbar lockup: registry mark + agore + separator + project name in its accent. */
export function BrandLogo() {
  return (
    <span className="inline-flex items-center gap-2">
      <AgoreMark className="size-5" />
      <span className="text-[15px] font-semibold tracking-tight">agore</span>
      <span className="h-3.5 w-px bg-foreground/25" />
      <span className="text-[11px] font-bold tracking-[0.22em] text-brand-periwinkle">EVAL</span>
    </span>
  );
}
