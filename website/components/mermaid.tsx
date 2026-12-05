'use client';

import { useEffect, useId, useState } from 'react';

type Mode = 'light' | 'dark';

interface ThemeTokens {
  page: string;
  text: string;
  muted: string;
  line: string;
  node: string;
  nodeAlt: string;
  border: string;
}

// Reuses the site's green accent: white background with dark green text in light mode, dark green background with light green text in dark mode.
const tokens: Record<Mode, ThemeTokens> = {
  light: {
    page: '#ffffff',
    text: '#064e3b',
    muted: '#475569',
    line: '#6b7280',
    node: '#ecfdf5',
    nodeAlt: '#f9fafb',
    border: '#10b981',
  },
  dark: {
    page: '#0a0a0a',
    text: '#ecfdf5',
    muted: '#d1d5db',
    line: '#6b7280',
    node: '#0f2e2a',
    nodeAlt: '#111827',
    border: '#34d399',
  },
};

function mermaidTheme(mode: Mode) {
  const t = tokens[mode];
  return {
    darkMode: mode === 'dark',
    background: 'transparent',
    fontFamily: 'var(--font-sans)',
    fontSize: '14px',
    primaryColor: t.node,
    primaryBorderColor: t.border,
    primaryTextColor: t.text,
    secondaryColor: t.nodeAlt,
    secondaryBorderColor: t.border,
    secondaryTextColor: t.text,
    tertiaryColor: t.nodeAlt,
    tertiaryBorderColor: t.border,
    tertiaryTextColor: t.text,
    mainBkg: t.node,
    nodeBorder: t.border,
    nodeTextColor: t.text,
    textColor: t.text,
    titleColor: t.text,
    lineColor: t.line,
    edgeLabelBackground: t.page,
    clusterBkg: 'transparent',
    clusterBorder: t.border,
    labelBackground: t.page,
    noteBkgColor: t.nodeAlt,
    noteTextColor: t.text,
    noteBorderColor: t.border,
  };
}

function readMode(): Mode {
  return document.documentElement.classList.contains('dark') ? 'dark' : 'light';
}

export function Mermaid({ chart }: { chart: string }) {
  const id = useId().replace(/[^a-zA-Z0-9_-]/g, '');
  const [mode, setMode] = useState<Mode>('light');
  const [ready, setReady] = useState(false);
  const [svg, setSvg] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  // Follows <html class="dark">; RootProvider toggles that class when the theme changes.
  useEffect(() => {
    const sync = () => setMode(readMode());
    sync();
    setReady(true);
    const observer = new MutationObserver(sync);
    observer.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['class'],
    });
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    if (!ready) return;
    let cancelled = false;
    setError(null);

    (async () => {
      try {
        const mermaid = (await import('mermaid')).default;
        mermaid.initialize({
          startOnLoad: false,
          theme: 'base',
          themeVariables: mermaidTheme(mode),
          fontFamily: 'var(--font-sans)',
          securityLevel: 'loose',
          suppressErrorRendering: true,
          flowchart: { useMaxWidth: false, htmlLabels: true },
        });
        const { svg: rendered } = await mermaid.render(
          `mermaid-${id}-${mode}`,
          chart,
        );
        if (!cancelled) setSvg(rendered);
      } catch (cause) {
        if (cancelled) return;
        console.error('mermaid render failed', cause);
        setSvg(null);
        setError(cause instanceof Error ? cause.message : String(cause));
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [chart, id, mode, ready]);

  return (
    <div className="not-prose my-6 overflow-x-auto">
      {svg ? (
        <div
          className="mx-auto flex w-fit min-w-full justify-center"
          dangerouslySetInnerHTML={{ __html: svg }}
        />
      ) : (
        <div>
          <pre className="rounded-lg border bg-muted/40 p-4 text-xs leading-relaxed text-muted-foreground">
            <code>{chart}</code>
          </pre>
          {error ? (
            <p className="mt-2 text-xs text-destructive">
              图渲染失败，已回退到源码。
            </p>
          ) : null}
        </div>
      )}
    </div>
  );
}
