import { HomeHeader } from '@/components/home-header';

export default async function Layout({
  params,
  children,
}: LayoutProps<'/[lang]'>) {
  const { lang } = await params;
  return (
    <div className="flex flex-1 flex-col">
      <HomeHeader lang={lang} />
      <div className="flex flex-1 flex-col">{children}</div>
    </div>
  );
}
