'use client';

import * as React from 'react';
import { Check, Copy } from 'lucide-react';

export interface AgoreCodeWindowTab {
  id: string;
  label: string;
  code: string;
}

export interface AgoreCodeWindowProps {
  tabs: AgoreCodeWindowTab[];
  defaultTab?: string;
  title?: string;
  ariaLabel?: string;
  className?: string;
}

/**
 * Single charcoal evidence window with in-window tab switching and a copy
 * button. Content is authored verbatim from repository configs and CLI docs;
 * the window stays static and readable without motion.
 */
export function AgoreCodeWindow({ tabs, defaultTab, title, ariaLabel, className }: AgoreCodeWindowProps) {
  const [activeId, setActiveId] = React.useState(defaultTab ?? tabs[0]?.id ?? '');
  const [copied, setCopied] = React.useState(false);
  const active = tabs.find((tab) => tab.id === activeId) ?? tabs[0];
  const copyTimer = React.useRef<ReturnType<typeof setTimeout> | null>(null);

  React.useEffect(() => () => {
    if (copyTimer.current) clearTimeout(copyTimer.current);
  }, []);

  const onCopy = async () => {
    if (!active) return;
    try {
      await navigator.clipboard.writeText(active.code);
    } catch {
      const textarea = document.createElement('textarea');
      textarea.value = active.code;
      textarea.style.position = 'fixed';
      textarea.style.opacity = '0';
      document.body.appendChild(textarea);
      textarea.select();
      document.execCommand('copy');
      document.body.removeChild(textarea);
    }
    setCopied(true);
    if (copyTimer.current) clearTimeout(copyTimer.current);
    copyTimer.current = setTimeout(() => setCopied(false), 1600);
  };

  if (!active) return null;

  return (
    <div
      className={['evidence-window overflow-hidden rounded-none', className].filter(Boolean).join(' ')}
      aria-label={ariaLabel}
    >
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-white/10 bg-white/[0.03] px-3 py-2 sm:px-4">
        <div className="flex min-w-0 flex-wrap items-center gap-1" role="tablist" aria-label={ariaLabel ?? title}>
          {tabs.length > 1 ? (
            tabs.map((tab) => (
              <button
                key={tab.id}
                type="button"
                role="tab"
                aria-selected={tab.id === active.id}
                onClick={() => setActiveId(tab.id)}
                className={[
                  'border px-2.5 py-1.5 font-mono text-[13px] leading-none transition-colors',
                  tab.id === active.id
                    ? 'border-brand-periwinkle/60 bg-brand-periwinkle/15 text-[#b9bcff]'
                    : 'border-transparent text-white/55 hover:border-white/15 hover:text-white/85',
                ].join(' ')}
              >
                {tab.label}
              </button>
            ))
          ) : (
            <span className="min-w-0 font-mono text-[13px] text-white/70">{title ?? tabs[0]?.label}</span>
          )}
        </div>
        <button
          type="button"
          onClick={onCopy}
          aria-label={copied ? '已复制' : '复制代码'}
          className="inline-flex shrink-0 items-center gap-1.5 border border-white/10 px-2.5 py-1.5 font-mono text-[13px] leading-none text-white/60 transition-colors hover:border-white/25 hover:text-white"
        >
          {copied ? <Check className="size-3.5 text-[#b9bcff]" /> : <Copy className="size-3.5" />}
          {copied ? '已复制' : '复制'}
        </button>
      </div>
      <pre className="m-0 overflow-x-auto px-4 py-4 font-mono text-[15px] leading-7 text-[#e5e5de]">
        <code>{active.code}</code>
      </pre>
    </div>
  );
}
