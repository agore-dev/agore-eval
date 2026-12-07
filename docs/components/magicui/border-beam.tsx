import { cn } from '@/lib/utils';

interface BorderBeamProps {
  className?: string;
  size?: number;
  duration?: number;
  borderWidth?: number;
  borderRadius?: number;
  anchor?: number;
  colorFrom?: string;
  colorTo?: string;
  delay?: number;
}

export function BorderBeam({
  className,
  size = 180,
  duration = 10,
  anchor = 90,
  borderWidth = 1.2,
  borderRadius = 16,
  colorFrom = 'var(--brand-mint)',
  colorTo = 'var(--brand-periwinkle)',
  delay = 0,
}: BorderBeamProps) {
  return (
    <div
      aria-hidden="true"
      style={
        {
          '--size': size,
          '--duration': `${duration}s`,
          '--anchor': anchor,
          '--border-width': borderWidth,
          '--color-from': colorFrom,
          '--color-to': colorTo,
          '--delay': `-${delay}s`,
          offsetPath: `rect(0 auto auto 0 round ${borderRadius}px)`,
          offsetAnchor: `${anchor}% 50%`,
          offsetDistance: '0%',
          width: size,
          height: `${borderWidth * 2}px`,
          background: `linear-gradient(to left, ${colorFrom}, ${colorTo}, transparent)`,
          maskImage: `linear-gradient(to left, ${colorFrom}, ${colorTo}, transparent)`,
        } as React.CSSProperties
      }
      className={cn(
        'pointer-events-none absolute rounded-[inherit] will-change-[offset-distance]',
        'animate-border-beam',
        className,
      )}
    />
  );
}
