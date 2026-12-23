'use client';

import { useEffect, useState, type RefObject } from 'react';
import { useInView, useReducedMotion } from 'motion/react';

/** Boolean reduced-motion flag; false until the client preference is known. */
export function useReducedMotionFlag(): boolean {
  return useReducedMotion() === true;
}

/**
 * Reveal state for scroll-driven scenes: `revealed` latches true once the
 * scene enters the viewport, while `inView` tracks continuous visibility so
 * ambient loops can pause offscreen.
 */
export function useRevealState<T extends Element>(ref: RefObject<T | null>) {
  const inView = useInView(ref, { amount: 0.25 });
  const [revealed, setRevealed] = useState(false);

  useEffect(() => {
    if (inView) setRevealed(true);
  }, [inView]);

  return { inView, revealed };
}

/**
 * Continuous on-screen state with a stable initial value so server rendering
 * and hydration agree. Used to pause ambient loops when scrolled away.
 */
export function useOnScreen<T extends Element>(ref: RefObject<T | null>, initial = true): boolean {
  const [onScreen, setOnScreen] = useState(initial);

  useEffect(() => {
    const element = ref.current;
    if (!element || typeof IntersectionObserver === 'undefined') return;
    const observer = new IntersectionObserver(
      ([entry]) => setOnScreen(entry.isIntersecting),
      { threshold: 0.2 },
    );
    observer.observe(element);
    return () => observer.disconnect();
  }, [ref]);

  return onScreen;
}
