'use client';

import * as React from 'react';
import { Monitor, Moon, Sun } from 'lucide-react';
import { useTheme } from 'next-themes';

export interface AgoreThemeToggleLabels { toggle: string; light: string; dark: string; system: string }
export interface AgoreThemeToggleProps { labels: AgoreThemeToggleLabels; className?: string }

const order = ['light', 'dark', 'system'] as const;

/** Cycles the site theme through light, dark and system. */
export function AgoreThemeToggle({ labels, className }: AgoreThemeToggleProps) {
  const { theme, setTheme } = useTheme();
  const [mounted, setMounted] = React.useState(false);
  React.useEffect(() => setMounted(true), []);
  const current = theme === 'light' || theme === 'dark' ? theme : 'system';
  const next = order[(order.indexOf(current) + 1) % order.length];
  const names = { light: labels.light, dark: labels.dark, system: labels.system };
  const label = `${labels.toggle}: ${mounted ? names[current] : names.system}`;
  return (
    <button type="button" onClick={() => setTheme(next)} aria-label={label} title={label}
      className={['inline-flex size-8 shrink-0 items-center justify-center rounded-none border border-transparent text-muted-foreground transition-colors hover:border-border hover:bg-muted hover:text-foreground', className].filter(Boolean).join(' ')}>
      {mounted ? (
        current === 'light' ? <Sun className="size-4" /> : current === 'dark' ? <Moon className="size-4" /> : <Monitor className="size-4" />
      ) : <Sun className="size-4 opacity-0" />}
    </button>
  );
}
