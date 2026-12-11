import { source } from '@/lib/source';
import { DocsLayout } from 'fumadocs-ui/layouts/docs';
import { baseOptions } from '@/lib/layout.shared';

export default async function Layout({
  params,
  children,
}: LayoutProps<'/[lang]/docs'>) {
  const { lang } = await params;
  const base = `/${lang}`;
  return (
    <DocsLayout
      tree={source.getPageTree(lang)}
      tabs={[
        {
          title: '用户文档',
          description: '安装、配置与运行评测',
          url: `${base}/docs/user`,
        },
        {
          title: '贡献者文档',
          description: '从源码开发、扩展与发布',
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
