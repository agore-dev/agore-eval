import { source } from '@/lib/source';
import { DocsLayout } from 'fumadocs-ui/layouts/docs';
import { baseOptions } from '@/lib/layout.shared';

export default async function Layout({
  params,
  children,
}: LayoutProps<'/[lang]/docs'>) {
  const { lang } = await params;
  const base = lang === 'zh' ? '' : '/en';
  return (
    <DocsLayout
      tree={source.getPageTree(lang)}
      tabs={[
        {
          title: lang === 'zh' ? '用户文档' : 'User guide',
          description:
            lang === 'zh' ? '安装、配置与运行评测' : 'Install, configure, and run evaluations',
          url: `${base}/docs/user`,
        },
        {
          title: lang === 'zh' ? '贡献者文档' : 'Contributor guide',
          description:
            lang === 'zh' ? '从源码开发、扩展与发布' : 'Develop, extend, and release from source',
          url: `${base}/docs/contributor`,
        },
      ]}
      sidebar={{ collapsible: false }}
      {...baseOptions(lang, { links: false })}
    >
      {children}
    </DocsLayout>
  );
}
