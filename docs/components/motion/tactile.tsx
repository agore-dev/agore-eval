'use client';

import { motion } from 'motion/react';
import type { ReactNode } from 'react';
import { useReducedMotionFlag } from './use-motion';

/** Square card wrapper with restrained hover feedback. */
export function TactileCard({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  const reduce = useReducedMotionFlag();
  return (
    <motion.div
      data-tactile-card=""
      className={className}
      whileHover={reduce ? undefined : { y: -2 }}
      transition={{ type: 'spring', stiffness: 420, damping: 32, mass: 0.6 }}
    >
      {children}
    </motion.div>
  );
}
