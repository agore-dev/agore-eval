import type { Root } from 'mdast';

type AnyNode = {
  type: string;
  lang?: string | null;
  value?: string;
  children?: AnyNode[];
  [key: string]: unknown;
};

// Replace ```mermaid fenced blocks with <Mermaid chart="..." /> for the client component to render.
// This avoids MDX node type packages and uses the plain object shape the component runtime recognizes.
function transform(node: AnyNode): void {
  if (!node.children) return;
  node.children = node.children.map((child) => {
    if (child.type === 'code' && child.lang === 'mermaid') {
      return {
        type: 'mdxJsxFlowElement',
        name: 'Mermaid',
        attributes: [
          {
            type: 'mdxJsxAttribute',
            name: 'chart',
            value: child.value ?? '',
          },
        ],
        children: [],
      } as AnyNode;
    }
    transform(child);
    return child;
  });
}

export function remarkMermaid() {
  return (tree: Root) => {
    transform(tree as unknown as AnyNode);
  };
}
