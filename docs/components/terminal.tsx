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
    <div className="not-prose my-6 overflow-hidden rounded-xl border border-zinc-800 bg-zinc-950 shadow-sm">
      <div className="flex items-center gap-1.5 border-b border-zinc-800 bg-zinc-900 px-4 py-2.5">
        <span className="size-3 rounded-full bg-[#ff5f57]" aria-hidden="true" />
        <span className="size-3 rounded-full bg-[#febc2e]" aria-hidden="true" />
        <span className="size-3 rounded-full bg-[#28c840]" aria-hidden="true" />
        {title ? (
          <span className="ml-2 truncate text-xs font-medium text-zinc-400">
            {title}
          </span>
        ) : null}
      </div>
      <pre className="m-0 overflow-x-auto whitespace-pre px-4 py-3 font-mono text-sm leading-6 text-zinc-100">
        {children}
      </pre>
    </div>
  );
}
