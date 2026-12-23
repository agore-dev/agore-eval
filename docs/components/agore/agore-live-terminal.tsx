'use client';

import { useRef, type CSSProperties } from 'react';
import { useOnScreen } from '@/components/motion/use-motion';

type Row = { label: string; state: string };

/** Derive the result bar from existing terminal values, never from invented data. */
function readProgress(rows: Row[], summary: string): number {
  const progressRow = rows.find((row) => row.label.toLowerCase() === 'progress');
  if (progressRow) {
    const match = progressRow.state.match(/(\d+)\s*\/\s*(\d+)/);
    if (match) {
      const done = Number(match[1]);
      const total = Number(match[2]);
      if (total > 0 && Number.isFinite(done)) return Math.max(0, Math.min(1, done / total));
    }
  }
  const passRate = summary.match(/pass_rate\s+([\d.]+)%/i);
  if (passRate) {
    const value = Number(passRate[1]);
    if (Number.isFinite(value)) return Math.max(0, Math.min(1, value / 100));
  }
  return 1;
}

/** Sequenced terminal driven by --lt-* accent variables; pauses offscreen and settles for reduced motion. */
export function AgoreLiveTerminal({ command, rows, summary, title, accent, accentInk, accentBright }: {
  command: string; rows: Row[]; summary: string; title: string; accent: string; accentInk: string; accentBright: string;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const onScreen = useOnScreen(ref);
  const progress = readProgress(rows, summary);

  return (
    <div
      ref={ref}
      data-inview={onScreen ? 'true' : 'false'}
      style={{
        '--lt-accent': accent,
        '--lt-accent-ink': accentInk,
        '--lt-accent-bright': accentBright,
        '--lt-progress': String(progress),
      } as CSSProperties}
      className="lt overflow-hidden rounded-none border-2 border-[var(--lt-accent)] bg-[#0a0f17] text-left shadow-[8px_8px_0_var(--brand-periwinkle)]"
    >
      <style>{`
        .lt .lt-type { overflow: hidden; white-space: nowrap; animation: lt-type 0.9s steps(26) both; }
        @keyframes lt-type { from { width: 0 } to { width: 100% } }
        .lt .lt-row { animation: lt-row 0.35s ease-out both; }
        @keyframes lt-row { from { transform: translateY(3px) } to { transform: none } }
        .lt .lt-fill { animation: lt-fill 0.8s ease-out both; transform-origin: left; transform: scaleX(0); }
        @keyframes lt-fill { from { transform: scaleX(0) } to { transform: scaleX(var(--lt-progress)) } }
        .lt .lt-exit { animation: lt-exit 0.35s ease-out both; }
        @keyframes lt-exit { from { transform: translateY(3px) } to { transform: none } }
        .lt[data-inview='false'] .lt-type,
        .lt[data-inview='false'] .lt-row,
        .lt[data-inview='false'] .lt-fill,
        .lt[data-inview='false'] .lt-exit { animation-play-state: paused; }
        @media (max-width: 767px) {
          .lt .lt-type, .lt .lt-row, .lt .lt-fill, .lt .lt-exit { animation: none; }
          .lt .lt-type { width: 100%; white-space: normal; overflow: visible; }
          .lt .lt-row, .lt .lt-exit { opacity: 1; transform: none; }
          .lt .lt-fill { transform: scaleX(var(--lt-progress)); }
        }
        @media (prefers-reduced-motion: reduce) {
          .lt .lt-type, .lt .lt-row, .lt .lt-fill, .lt .lt-exit { animation: none; }
          .lt .lt-type { width: 100%; white-space: normal; overflow: visible; }
          .lt .lt-row, .lt .lt-exit { opacity: 1; transform: none; }
          .lt .lt-fill { transform: scaleX(var(--lt-progress)); }
        }
      `}</style>
      <div className="flex items-center border-b border-white/10 px-4 py-3">
        <span className="font-mono text-[11px] text-white/70">{title}</span>
      </div>
      <div className="p-5 font-mono text-[12px] leading-6">
        <div className="text-[var(--lt-accent)]">
          <span className="lt-type inline-block max-w-full align-bottom">
            $ <span className="text-white/85">{command}</span><span className="lt-caret">▌</span>
          </span>
        </div>
        <div className="mt-3 space-y-1.5">
          {rows.map((row, i) => (
            <div key={row.label} className="lt-row flex items-baseline gap-2" style={{ animationDelay: `${0.75 + i * 0.14}s` }}>
              <span className="text-white/60">{row.label}</span>
              <span className="flex-1 border-b border-dotted border-white/10" />
              <span className={row.state.includes('✓') ? 'text-brand-mint' : 'text-[var(--lt-accent)]'}>{row.state}</span>
            </div>
          ))}
        </div>
        <div className="mt-4 h-1 overflow-hidden bg-white/10" aria-hidden="true">
          <div className="lt-fill h-full bg-[var(--lt-accent)]" style={{ animationDelay: '1.35s' }} />
        </div>
        <div className="lt-exit mt-3 flex items-center justify-between text-[11px]" style={{ animationDelay: '1.95s' }}>
          <span className="text-white/70">{summary}</span>
          <span className="font-semibold text-brand-mint">exit 0</span>
        </div>
      </div>
    </div>
  );
}
