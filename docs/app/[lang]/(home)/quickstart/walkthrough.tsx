'use client';

import * as React from 'react';
import { AgoreCodeWindow, type AgoreCodeWindowTab } from '@/components/agore/agore-code-window';
import { useHashTab } from '@/components/agore/use-hash-tab';

export interface WalkthroughStep {
  /** Natural-language step title; never prefixed with `$`. */
  title: string;
  /** Real shell command rendered with a `$` prompt; omit for prose steps. */
  command?: string;
  body: string;
}

export interface WalkthroughTab {
  id: string;
  label: string;
  steps: WalkthroughStep[];
  windowTitle: string;
  windows: AgoreCodeWindowTab[];
  ariaLabel: string;
}

/**
 * Progressive walkthrough: a light, hash-anchored tab strip switches the
 * numbered steps and the single charcoal command window beside them. CI and
 * similar stages may ship several code sub-windows, each with its own hash.
 */
export function Walkthrough({ tabs, ariaLabel }: { tabs: WalkthroughTab[]; ariaLabel: string }) {
  const ids = React.useMemo(() => tabs.map((tab) => tab.id), [tabs]);
  const [activeId, select] = useHashTab(ids, tabs[0]?.id ?? '');
  const active = tabs.find((tab) => tab.id === activeId) ?? tabs[0];
  if (!active) return null;

  return (
    <div>
      <div className="flex flex-wrap gap-1 border-b border-border" role="tablist" aria-label={ariaLabel}>
        {tabs.map((tab) => (
          <button
            key={tab.id}
            id={`tab-${tab.id}`}
            type="button"
            role="tab"
            aria-selected={tab.id === active.id}
            onClick={() => select(tab.id)}
            className={[
              '-mb-px border-b-2 px-4 py-2.5 text-[15px] font-medium transition-colors',
              tab.id === active.id
                ? 'border-brand-periwinkle text-brand-periwinkle-ink dark:text-brand-periwinkle'
                : 'border-transparent text-muted-foreground hover:border-border hover:text-foreground',
            ].join(' ')}
          >
            {tab.label}
          </button>
        ))}
      </div>
      <div className="mt-8 grid gap-8 lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)] lg:items-start">
        <ol className="flex flex-col">
          {active.steps.map((step, index) => (
            <li key={step.title} className="relative flex gap-4 pb-8 last:pb-0">
              <div className="flex flex-col items-center">
                <span className="flex size-8 shrink-0 items-center justify-center border border-brand-periwinkle/40 bg-brand-periwinkle-soft font-mono text-[13px] font-semibold text-brand-periwinkle-ink dark:text-brand-periwinkle">
                  {String(index + 1).padStart(2, '0')}
                </span>
                {index < active.steps.length - 1 ? (
                  <span className="mt-2 w-px flex-1 bg-border" aria-hidden="true" />
                ) : null}
              </div>
              <div className="min-w-0 pt-0.5">
                <h3 className="text-[15px] font-semibold text-foreground">{step.title}</h3>
                {step.command ? (
                  <p className="mt-1.5 break-words font-mono text-[15px] font-medium text-foreground">
                    <span className="mr-1.5 text-brand-periwinkle-ink dark:text-brand-periwinkle" aria-hidden="true">$</span>
                    {step.command}
                  </p>
                ) : null}
                <p className="mt-1.5 text-[15px] leading-7 text-muted-foreground">{step.body}</p>
              </div>
            </li>
          ))}
        </ol>
        <AgoreCodeWindow
          ariaLabel={active.ariaLabel}
          title={active.windowTitle}
          tabs={active.windows}
        />
      </div>
    </div>
  );
}
