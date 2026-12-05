import { defineConfig } from 'fumadocs-mdx/config';
import {
  rehypeCodeDefaultOptions,
  transformerIcon,
} from 'fumadocs-core/mdx-plugins/rehype-code';
import { remarkMdxFiles } from 'fumadocs-core/mdx-plugins/remark-mdx-files';
import { remarkMermaid } from './lib/remark-mermaid';

const languageTitles: Record<string, string> = {
  bash: 'Shell',
  zsh: 'Shell',
  sh: 'Shell',
  shell: 'Shell',
  yaml: 'YAML',
  json: 'JSON',
  jsonc: 'JSON',
  go: 'Go',
  ts: 'TypeScript',
  tsx: 'TSX',
  js: 'JavaScript',
  jsx: 'JSX',
  mdx: 'MDX',
  md: 'Markdown',
  python: 'Python',
  py: 'Python',
  diff: 'Diff',
  text: 'Text',
};

// Code blocks get a language header even without an explicit `title`, so the
// Shiki icon injected by transformerIcon is always visible.
function transformerDefaultTitle() {
  return {
    name: 'rehype-code:default-title',
    pre(this: { options?: { lang?: string } }, node: any) {
      const lang = this.options?.lang;
      if (!lang) return;
      node.properties ??= {};
      if (node.properties.title) return;
      node.properties.title = languageTitles[lang] ?? lang.toUpperCase();
    },
  };
}

export default defineConfig({
  mdxOptions: {
    remarkPlugins: (plugins) => [remarkMdxFiles, remarkMermaid, ...plugins],
    rehypeCodeOptions: {
      ...rehypeCodeDefaultOptions,
      transformers: [
        ...(rehypeCodeDefaultOptions.transformers ?? []),
        transformerIcon(),
        transformerDefaultTitle(),
      ],
    },
  },
});
