import type { ReactNode } from 'react';

export interface TerminalProps {
  title?: string;
  children: ReactNode;
}

/**
 * Renders command output as a dark terminal window. Content is authored
 * verbatim in MDX, so newlines and indentation are preserved by `pre`.
 */
export function Terminal({ title, children }: TerminalProps) {
  return (
    <div className="not-prose evidence-window my-6 overflow-hidden rounded-none">
      <div className="flex items-center border-b border-white/10 bg-white/[0.03] px-4 py-2.5">
        {title ? (
          <span className="min-w-0 break-words font-mono text-[13px] leading-tight font-medium text-white/70">
            {title}
          </span>
        ) : null}
      </div>
      <pre
        role="region"
        tabIndex={0}
        aria-label={title ?? 'Terminal output'}
        className="m-0 overflow-x-auto px-4 py-3 font-mono text-[15px] leading-7 text-[#e5e5de]"
      >
        {children}
      </pre>
    </div>
  );
}
