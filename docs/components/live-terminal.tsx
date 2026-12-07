type Row = { label: string; state: string };

/**
 * A looping "recorded" terminal: the command types itself, rule rows light
 * up one by one, a progress bar fills, and the exit line fades in — pure CSS,
 * so it stays crisp at any scale and follows the project accent.
 *
 * The panel is always brand-night (it lives inside the dark hero card);
 * the accent arrives via --lt-* variables from the caller.
 */
export function LiveTerminal({
  command,
  rows,
  summary,
  title,
  accent,
  accentInk,
  accentBright,
}: {
  command: string;
  rows: Row[];
  summary: string;
  title: string;
  accent: string;
  accentInk: string;
  accentBright: string;
}) {
  return (
    <div
      style={
        {
          '--lt-accent': accent,
          '--lt-accent-ink': accentInk,
          '--lt-accent-bright': accentBright,
        } as React.CSSProperties
      }
      className="lt overflow-hidden rounded-2xl border border-[color-mix(in_srgb,var(--lt-accent)_22%,rgba(255,255,255,0.1))] bg-[#0a0f17] text-left shadow-[0_24px_80px_-32px_color-mix(in_srgb,var(--lt-accent)_35%,transparent)]"
    >
      <style>{`
        .lt .lt-type { overflow: hidden; white-space: nowrap; animation: lt-type 7s steps(26) infinite; }
        @keyframes lt-type { 0%,6% { width: 0 } 26%,100% { width: 100% } }
        .lt .lt-caret { animation: lt-blink 1s steps(1) infinite; }
        @keyframes lt-blink { 50% { opacity: 0 } }
        .lt .lt-row { animation: lt-row 7s ease-out infinite; opacity: 0; }
        @keyframes lt-row { 0%,4% { opacity: 0; transform: translateY(3px) } 12%,92% { opacity: 1; transform: none } 100% { opacity: 0 } }
        .lt .lt-fill { animation: lt-fill 7s ease-in-out infinite; transform-origin: left; }
        @keyframes lt-fill { 0%,38% { transform: scaleX(0) } 62%,92% { transform: scaleX(1) } 100% { transform: scaleX(0) } }
        .lt .lt-exit { animation: lt-exit 7s ease-out infinite; opacity: 0; }
        @keyframes lt-exit { 0%,60% { opacity: 0 } 72%,92% { opacity: 1 } 100% { opacity: 0 } }
      `}</style>
      <div className="flex items-center gap-2 border-b border-white/10 px-4 py-3">
        <span className="size-2.5 rounded-full bg-white/15" />
        <span className="size-2.5 rounded-full bg-white/15" />
        <span className="size-2.5 rounded-full bg-[color-mix(in_srgb,var(--lt-accent)_60%,rgba(255,255,255,0.15))]" />
        <span className="ml-3 font-mono text-[11px] text-white/40">{title}</span>
        <span className="ml-auto rounded bg-[color-mix(in_srgb,var(--lt-accent)_15%,transparent)] px-2 py-0.5 font-mono text-[10px] text-[var(--lt-accent)]">
          REC
        </span>
      </div>
      <div className="p-5 font-mono text-[12px] leading-6">
        <div className="text-[var(--lt-accent)]">
          <span className="lt-type inline-block max-w-full align-bottom">
            $ <span className="text-white/85">{command}</span>
            <span className="lt-caret">▌</span>
          </span>
        </div>
        <div className="mt-3 space-y-1.5">
          {rows.map((row, i) => (
            <div
              key={row.label}
              className="lt-row flex items-baseline gap-2"
              style={{ animationDelay: `${1.6 + i * 0.45}s` }}
            >
              <span className="text-white/60">{row.label}</span>
              <span className="flex-1 border-b border-dotted border-white/10" />
              <span className="text-[var(--lt-accent)]">{row.state}</span>
            </div>
          ))}
        </div>
        <div className="mt-4 h-1 overflow-hidden rounded-full bg-white/10">
          <div className="lt-fill h-full rounded-full bg-[linear-gradient(90deg,var(--lt-accent-ink),var(--lt-accent-bright))]" />
        </div>
        <div className="lt-exit mt-3 flex items-center justify-between text-[11px]">
          <span className="text-white/55">{summary}</span>
          <span className="font-semibold text-[var(--lt-accent)]">exit 0</span>
        </div>
      </div>
    </div>
  );
}
