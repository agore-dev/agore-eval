import { highlight } from 'fumadocs-core/highlight';

export type CodeWindowLang = 'yaml' | 'bash' | 'json' | 'shell' | 'text' | 'markdown' | 'xml';

/**
 * Build-time Shiki highlighting for the charcoal evidence windows: the HTML
 * is generated during static prerender, so no highlighter ships to the client.
 */
export async function highlightCode(code: string, lang: CodeWindowLang) {
  return highlight(code, {
    lang: lang as 'yaml',
    theme: 'github-dark-default',
  });
}
