'use client';

import { useEffect, useId, useState } from 'react';

type Mode = 'light' | 'dark';
const keys = ['--background', '--foreground', '--secondary', '--secondary-foreground', '--muted-foreground', '--border', '--accent'] as const;
const fallbacks: Record<Mode, Record<string, string>> = {
  light: {
    '--background': '#f7f7f2', '--foreground': '#111318', '--secondary': '#efefe8',
    '--secondary-foreground': '#111318', '--muted-foreground': '#464c57',
    '--border': '#e2e1d8', '--accent': '#eef0ff',
  },
  dark: {
    '--background': '#111318', '--foreground': '#f5f5f0', '--secondary': '#1f232c',
    '--secondary-foreground': '#f5f5f0', '--muted-foreground': '#aab3c2',
    '--border': '#2a2f3b', '--accent': '#1e1f38',
  },
};

const readMode = (): Mode => (document.documentElement.classList.contains('dark') ? 'dark' : 'light');

function themeVariables(mode: Mode) {
  const style = getComputedStyle(document.documentElement);
  const c = (name: (typeof keys)[number]) => {
    const raw = style.getPropertyValue(name).trim();
    return /^#(?:[0-9a-f]{3}|[0-9a-f]{6})$/i.test(raw) ? raw : fallbacks[mode][name];
  };
  const background = c('--background');
  const fg = c('--foreground');
  const muted = c('--muted-foreground');
  const border = c('--border');
  const node = c('--secondary');
  const nodeText = c('--secondary-foreground');
  return {
    darkMode: mode === 'dark', background: 'transparent', fontFamily: 'var(--font-sans)', fontSize: '14px',
    primaryColor: node, primaryTextColor: nodeText, primaryBorderColor: muted,
    secondaryColor: c('--accent'), secondaryTextColor: nodeText, secondaryBorderColor: muted,
    tertiaryColor: node, tertiaryTextColor: nodeText, tertiaryBorderColor: muted, lineColor: muted,
    textColor: fg, mainBkg: node, nodeBorder: muted, nodeTextColor: nodeText,
    clusterBkg: background, clusterBorder: border, titleColor: fg, edgeLabelBackground: background,
    noteBkgColor: node, noteTextColor: fg, noteBorderColor: border, arrowheadColor: muted,
  };
}

/** Theme-aware Mermaid renderer: hex CSS vars, strict security, en/zh errors. */
export function AgoreMermaid({ chart, className, ariaLabel }: { chart: string; className?: string; ariaLabel?: string }) {
  const domId = useId().replace(/[^a-zA-Z0-9]/g, '');
  const [mode, setMode] = useState<Mode>('light');
  const [ready, setReady] = useState(false);
  const [svg, setSvg] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const sync = () => setMode(readMode());
    sync();
    setReady(true);
    const observer = new MutationObserver(sync);
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] });
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    if (!ready) return;
    let cancelled = false;
    setError(null);
    setSvg(null);
    void (async () => {
      try {
        const mermaid = (await import('mermaid')).default;
        mermaid.initialize({
          startOnLoad: false, securityLevel: 'strict', suppressErrorRendering: true,
          theme: 'base', themeVariables: themeVariables(mode), fontFamily: 'var(--font-sans)',
          flowchart: { useMaxWidth: true },
        });
        const { svg: rendered } = await mermaid.render(`mermaid-${domId}-${mode}`, chart);
        if (!cancelled) setSvg(rendered);
      } catch (cause) {
        if (!cancelled) {
          setSvg(null);
          setError(cause instanceof Error ? cause.message : String(cause));
        }
      }
    })();
    return () => { cancelled = true; };
  }, [chart, domId, mode, ready]);

  const zh = typeof document !== 'undefined' && document.documentElement.lang.toLowerCase().startsWith('zh');
  return (
    <figure className={['not-prose my-6 overflow-x-auto rounded-none border border-foreground/20 bg-fd-card px-4 py-4 text-center', className].filter(Boolean).join(' ')}
      aria-label={ariaLabel} data-mermaid="">
      {error !== null ? (
        <div className="text-start">
          <p className="mb-2 text-sm font-medium text-fd-warning">
            {zh ? `Mermaid 图表渲染失败${error ? `: ${error}` : ''}，已回退到源码。` : `Mermaid diagram failed to render${error ? `: ${error}` : ''}; showing the source.`}
          </p>
          <pre role="region" tabIndex={0} aria-label={zh ? 'Mermaid 图表源码' : 'Mermaid diagram source'} className="overflow-x-auto rounded-none bg-fd-muted p-3 text-[13px] text-fd-muted-foreground">{chart}</pre>
        </div>
      ) : svg === null ? (
        <div className="mx-auto h-24 w-full max-w-lg animate-pulse rounded-none bg-fd-muted motion-reduce:animate-none" aria-hidden />
      ) : (
        <div className="mx-auto [&_svg]:mx-auto [&_svg]:h-auto [&_svg]:max-w-full" dangerouslySetInnerHTML={{ __html: svg }} />
      )}
    </figure>
  );
}
