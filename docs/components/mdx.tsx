import defaultMdxComponents from 'fumadocs-ui/mdx';
import { File, Files, Folder } from 'fumadocs-ui/components/files';
import { ImageZoom } from 'fumadocs-ui/components/image-zoom';
import { Step, Steps } from 'fumadocs-ui/components/steps';
import { Tab, Tabs } from 'fumadocs-ui/components/tabs';
import type { MDXComponents } from 'mdx/types';
import { ApiKeySetup } from './api-key-setup';
import { Mermaid } from './mermaid';
import { Terminal } from './terminal';
import { TuiKeymap } from './tui-keymap';

export function getMDXComponents(components?: MDXComponents) {
  return {
    ...defaultMdxComponents,
    img: (props) => <ImageZoom {...(props as any)} />,
    ImageZoom,
    File,
    Files,
    Folder,
    Step,
    Steps,
    Tab,
    Tabs,
    Mermaid,
    Terminal,
    ApiKeySetup,
    TuiKeymap,
    ...components,
  } satisfies MDXComponents;
}

export const useMDXComponents = getMDXComponents;

declare global {
  type MDXProvidedComponents = ReturnType<typeof getMDXComponents>;
}
