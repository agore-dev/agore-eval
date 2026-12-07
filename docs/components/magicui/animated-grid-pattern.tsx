'use client';

import { useEffect, useId, useRef, useState } from 'react';
import { motion } from 'motion/react';
import { cn } from '@/lib/utils';

interface AnimatedGridPatternProps {
  width?: number;
  height?: number;
  x?: number;
  y?: number;
  strokeDasharray?: number;
  numSquares?: number;
  className?: string;
  maxOpacity?: number;
  duration?: number;
}

export function AnimatedGridPattern({
  width = 48,
  height = 48,
  x = -1,
  y = -1,
  strokeDasharray = 0,
  numSquares = 32,
  className,
  maxOpacity = 0.18,
  duration = 4,
  ...props
}: AnimatedGridPatternProps) {
  const id = useId();
  const containerRef = useRef<SVGSVGElement>(null);
  const [dimensions, setDimensions] = useState({ width: 0, height: 0 });
  const [squares, setSquares] = useState<Array<{ id: number; pos: [number, number] }>>([]);

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    const update = () => {
      const { width: w, height: h } = el.getBoundingClientRect();
      setDimensions({ width: w, height: h });
    };
    update();
    const observer = new ResizeObserver(update);
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    if (!dimensions.width || !dimensions.height) return;
    const cols = Math.ceil(dimensions.width / width);
    const rows = Math.ceil(dimensions.height / height);
    const total = Math.max(1, cols * rows);
    setSquares(
      Array.from({ length: numSquares }, (_, i) => ({
        id: i,
        pos: [
          Math.floor(Math.random() * cols),
          Math.floor(Math.random() * rows),
        ] as [number, number],
      })).filter(() => total > 0),
    );
  }, [dimensions, width, height, numSquares]);

  return (
    <svg
      ref={containerRef}
      aria-hidden="true"
      className={cn(
        'pointer-events-none absolute inset-0 h-full w-full fill-transparent stroke-current',
        className,
      )}
      {...props}
    >
      <defs>
        <pattern
          id={id}
          width={width}
          height={height}
          patternUnits="userSpaceOnUse"
          x={x}
          y={y}
        >
          <path d={`M ${width} 0 L 0 0 0 ${height}`} fill="none" strokeDasharray={strokeDasharray} />
        </pattern>
      </defs>
      <rect width="100%" height="100%" fill={`url(#${id})`} />
      {squares.map(({ pos: [sx, sy], id: squareId }) => (
        <motion.rect
          key={squareId}
          width={width - 1}
          height={height - 1}
          x={sx * width + 1}
          y={sy * height + 1}
          fill="currentColor"
          stroke="none"
          initial={{ opacity: 0 }}
          animate={{
            opacity: [0, maxOpacity, 0],
            transition: {
              duration,
              repeat: Infinity,
              delay: Math.random() * 4,
              repeatType: 'reverse',
            },
          }}
        />
      ))}
    </svg>
  );
}
