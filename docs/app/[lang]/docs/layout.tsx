import { source } from '@/lib/source';
import { DocsLayout } from 'fumadocs-ui/layouts/docs';
import { AgoreMark } from '@/components/agore/agore-logo';
import { AgoreMobileSidebarGuard } from '@/components/agore/agore-mobile-sidebar-guard';
import { AgoreDocsLandmarks } from '@/components/agore/agore-docs-landmarks';
import { baseOptions } from '@/lib/layout.shared';

export default async function Layout({
  params,
  children,
}: LayoutProps<'/[lang]/docs'>) {
  const { lang } = await params;
  return (
    <DocsLayout
      tree={source.getPageTree(lang)}
      sidebar={{
        collapsible: false,
        footer: (
          <a
            href={`https://agore.dev/${lang}`}
            target="_blank"
            rel="noreferrer"
            className="mt-2 flex items-center justify-between gap-2 rounded-none border border-fd-border px-3 py-2 text-xs text-fd-muted-foreground transition-colors hover:border-fd-primary/40 hover:bg-fd-accent hover:text-fd-foreground"
          >
            <span className="inline-flex items-center gap-2">
              <AgoreMark className="size-4" />
              <span lang="en">agore.dev</span>
            </span>
            <span className="font-mono text-[10px]">agore.dev/{lang}</span>
          </a>
        ),
      }}
      {...baseOptions(lang, { links: false })}
    >
      <AgoreMobileSidebarGuard />
      <AgoreDocsLandmarks />
      {children}
    </DocsLayout>
  );
}
