import { docsLlms, source } from '@/lib/source';
import { getPageMarkdownUrl, splitLocaleSegment } from '@/lib/shared';
import { notFound } from 'next/navigation';

export const revalidate = false;
export const dynamic = 'force-static';

export async function GET(_req: Request, { params }: RouteContext<'/llms.mdx/docs/[[...slug]]'>) {
  const { slug } = await params;
  const { locale, segments } = splitLocaleSegment(slug ?? []);
  const page = source.getPage(segments.slice(0, -1), locale);
  if (!page) notFound();

  return new Response(await docsLlms.page(page), {
    headers: {
      'Content-Type': 'text/markdown',
    },
  });
}

export function generateStaticParams() {
  return source.getLanguages().flatMap(({ pages }) =>
    pages.map((page) => ({
      slug: getPageMarkdownUrl(page).segments,
    })),
  );
}
