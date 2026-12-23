import { source } from '@/lib/source';
import {
  DocsBody,
  DocsDescription,
  DocsPage,
  DocsTitle,
  MarkdownCopyButton,
} from 'fumadocs-ui/layouts/docs/page';
import { notFound } from 'next/navigation';
import { getMDXComponents } from '@/components/mdx';
import { AgoreViewOptionsPopover } from '@/components/agore/agore-view-options';
import type { Metadata } from 'next';
import type { ComponentProps } from 'react';
import { createRelativeLink } from 'fumadocs-ui/mdx';
import { getPageImageUrl, gitConfig, siteUrl } from '@/lib/shared';

export default async function Page(
  props: PageProps<'/[lang]/docs/[[...slug]]'>,
) {
  const params = await props.params;
  const page = source.getPage(params.slug, params.lang);
  if (!page) notFound();

  const MDX = page.data.body;
  const markdownUrl = `${page.url}.md`;
  const RelativeLink = createRelativeLink(source, page);
  const DocLink = ({ href, ...rest }: ComponentProps<'a'>) => {
    if (typeof href === 'string' && /\.(?:html|md|txt)(?:[?#]|$)/.test(href)) {
      return <a href={href} {...rest} />;
    }
    return <RelativeLink href={href} {...rest} />;
  };

  return (
    <DocsPage toc={page.data.toc} full={page.data.full}>
      <DocsTitle>{page.data.title}</DocsTitle>
      <DocsDescription className="mb-0">{page.data.description}</DocsDescription>
      <div className="flex flex-row gap-2 items-center border-b pb-6">
        <MarkdownCopyButton markdownUrl={markdownUrl} />
        <AgoreViewOptionsPopover
          markdownUrl={markdownUrl}
          pageUrl={`${siteUrl}${page.url}`}
          githubUrl={`https://github.com/${gitConfig.user}/${gitConfig.repo}/blob/${gitConfig.branch}/docs/content/docs/${encodeURI(page.path)}`}
        />
      </div>
      <DocsBody>
        <MDX
          components={getMDXComponents({
            a: DocLink,
          })}
        />
      </DocsBody>
    </DocsPage>
  );
}

export async function generateStaticParams() {
  return source.generateParams();
}

export async function generateMetadata(
  props: PageProps<'/[lang]/docs/[[...slug]]'>,
): Promise<Metadata> {
  const params = await props.params;
  const page = source.getPage(params.slug, params.lang);
  if (!page) notFound();

  // `/zh/...` and `/en/...` mirror each other structurally; English pages
  // that fall back to Chinese content still resolve to `/en/...` (see
  // `source.getPage`), so the alternates only swap the locale prefix.
  const docPath = page.url.replace(/^\/(en|zh)/, '');
  const enUrl = `/en${docPath}`;
  const zhUrl = `/zh${docPath}`;

  return {
    title: page.data.title,
    description: page.data.description,
    alternates: {
      canonical: page.url,
      languages: {
        en: enUrl,
        zh: zhUrl,
        'x-default': enUrl,
      },
    },
    openGraph: {
      images: getPageImageUrl(page).url,
    },
  };
}
