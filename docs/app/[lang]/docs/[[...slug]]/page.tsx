import { source } from '@/lib/source';
import {
  DocsBody,
  DocsDescription,
  DocsPage,
  DocsTitle,
} from 'fumadocs-ui/layouts/docs/page';
import { notFound } from 'next/navigation';
import { getMDXComponents } from '@/components/mdx';
import type { Metadata } from 'next';
import { createRelativeLink } from 'fumadocs-ui/mdx';
import { getPageImageUrl } from '@/lib/shared';

export default async function Page(
  props: PageProps<'/[lang]/docs/[[...slug]]'>,
) {
  const params = await props.params;
  if (params.lang === 'zh' && !params.slug?.length) {
    // `redirect()` is not supported by static export, so emit a static
    // client-side redirect instead. Cloudflare also redirects this path via
    // public/_redirects.
    return (
      <div>
        <meta httpEquiv="refresh" content="0; url=/zh/docs/user" />
        <p>
          正在转到 <a href="/zh/docs/user">用户文档</a>。
        </p>
      </div>
    );
  }
  const page = source.getPage(params.slug, params.lang);
  if (!page) notFound();

  const MDX = page.data.body;

  return (
    <DocsPage toc={page.data.toc} full={page.data.full}>
      <DocsTitle>{page.data.title}</DocsTitle>
      <DocsDescription className="mb-0">{page.data.description}</DocsDescription>
      <DocsBody>
        <MDX
          components={getMDXComponents({
            a: createRelativeLink(source, page),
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
