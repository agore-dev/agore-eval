import type { Root } from 'mdast';

type AnyNode = {
  type: string;
  lang?: string | null;
  value?: string;
  children?: AnyNode[];
  [key: string]: unknown;
};

// 把 ```mermaid 围栏代码块替换为 <Mermaid chart="..." />，交由客户端组件渲染。
// 这里不依赖 mdx 节点类型包，只用组件运行时能识别的普通对象结构。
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
