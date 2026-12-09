import { SiteHeader } from '@/components/site-header';

export default async function Layout({
  params,
  children,
}: LayoutProps<'/[lang]'>) {
  const { lang } = await params;
  return (
    <div className="flex flex-1 flex-col">
      <SiteHeader lang={lang} />
      <div className="flex flex-1 flex-col">{children}</div>
    </div>
  );
}
