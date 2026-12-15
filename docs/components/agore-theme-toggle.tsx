'use client';

import * as React from 'react';
import { Monitor, Moon, Sun } from 'lucide-react';
import { useTheme } from 'next-themes';

export interface AgoreThemeToggleLabels {
  /** Accessible label prefix, for example `Toggle theme`. */
  toggle: string;
  light: string;
  dark: string;
  system: string;
}

export interface AgoreThemeToggleProps {
  labels: AgoreThemeToggleLabels;
  className?: string;
}

const order = ['light', 'dark', 'system'] as const;

/**
 * Theme toggle shared by all Agore sites. A single button cycles through
 * light, dark and system, showing the icon of the active theme. Every Agore
 * site runs next-themes, so no extra primitive is needed.
 */
export function AgoreThemeToggle({ labels, className }: AgoreThemeToggleProps) {
  const { theme, setTheme } = useTheme();
  const [mounted, setMounted] = React.useState(false);

  React.useEffect(() => setMounted(true), []);

  const current = theme === 'light' || theme === 'dark' ? theme : 'system';
  const next = order[(order.indexOf(current as (typeof order)[number]) + 1) % order.length];
  const names: Record<(typeof order)[number], string> = {
    light: labels.light,
    dark: labels.dark,
    system: labels.system,
  };

  return (
    <button
      type="button"
      onClick={() => setTheme(next)}
      aria-label={`${labels.toggle}: ${mounted ? names[current] : names.system}`}
      title={`${labels.toggle}: ${mounted ? names[current] : names.system}`}
      className={[
        'inline-flex size-8 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground',
        className,
      ]
        .filter(Boolean)
        .join(' ')}
    >
      {mounted ? (
        current === 'light' ? (
          <Sun className="size-4" />
        ) : current === 'dark' ? (
          <Moon className="size-4" />
        ) : (
          <Monitor className="size-4" />
        )
      ) : (
        <Sun className="size-4 opacity-0" />
      )}
    </button>
  );
}
