/**
 * Agore brand mark rendered as inline SVG + HTML text (never an image), so
 * size and color stay consistent across nav, footer and menus. The symbol
 * strokes default to the dual ecosystem colors; pass `strokes` to tint it
 * with a single project accent.
 */
export function BrandSymbol({
  className,
  strokes = ['#68E0B4', '#8A8FF0'],
}: {
  className?: string;
  strokes?: [string, string];
}) {
  return (
    <svg viewBox="0 0 100 100" className={className} aria-hidden>
      <path d="M22 74 L48 22" fill="none" stroke={strokes[0]} strokeWidth="15" strokeLinecap="round" />
      <path d="M56 43 L79 75" fill="none" stroke={strokes[1]} strokeWidth="15" strokeLinecap="round" />
      <circle cx="49" cy="76" r="7.5" fill="currentColor" />
      <circle cx="22" cy="74" r="2.8" fill="currentColor" />
    </svg>
  );
}

/** Navbar lockup: symbol + agore + separator + project name in its accent. */
export function BrandLogo() {
  return (
    <span className="inline-flex items-center gap-2">
      <BrandSymbol className="size-5" />
      <span className="text-[15px] font-semibold tracking-tight">agore</span>
      <span className="h-3.5 w-px bg-foreground/25" />
      <span className="text-[11px] font-bold tracking-[0.22em] text-brand-periwinkle">EVAL</span>
    </span>
  );
}
