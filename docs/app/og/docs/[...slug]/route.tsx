import { source } from '@/lib/source';
import { notFound } from 'next/navigation';
import { generateOGImage } from 'fumadocs-ui/og';
import { appName, getPageImageUrl, splitLocaleSegment } from '@/lib/shared';

export const revalidate = false;
export const dynamic = 'force-static';

export async function GET(_req: Request, { params }: RouteContext<'/og/docs/[...slug]'>) {
  const { slug } = await params;
  const { locale, segments } = splitLocaleSegment(slug ?? []);
  const page = source.getPage(segments.slice(0, -1), locale);
  if (!page) notFound();

  return generateOGImage({
    title: page.data.title,
    description: page.data.description,
    site: appName,
  });
}

export function generateStaticParams() {
  return source.getLanguages().flatMap(({ pages }) =>
    pages.map((page) => ({
      slug: getPageImageUrl(page).segments,
    })),
  );
}
