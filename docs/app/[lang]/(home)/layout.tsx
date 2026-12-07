import { HomeLayout } from 'fumadocs-ui/layouts/home';
import { baseOptions } from '@/lib/layout.shared';

export default async function Layout({
  params,
  children,
}: LayoutProps<'/[lang]'>) {
  const { lang } = await params;
  return (
    <div className="dark landing-night flex flex-1 flex-col">
      <HomeLayout {...baseOptions(lang)}>{children}</HomeLayout>
    </div>
  );
}
