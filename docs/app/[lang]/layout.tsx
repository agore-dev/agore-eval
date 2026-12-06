import { RootProvider } from 'fumadocs-ui/provider/next';
import { i18nProvider } from 'fumadocs-ui/i18n';
import '../globals.css';
import { Inter } from 'next/font/google';
import type { Metadata } from 'next';
import { translations } from '@/lib/layout.shared';
import { i18n } from '@/lib/i18n';

const inter = Inter({
  subsets: ['latin'],
});

export const metadata: Metadata = {
  // Static export bakes absolute OG URLs at build time. Set
  // NEXT_PUBLIC_SITE_URL when the site moves to a custom domain.
  metadataBase: new URL(process.env.NEXT_PUBLIC_SITE_URL ?? 'https://agore-eval.pages.dev'),
  title: 'Agore Eval',
  description: '无侵入、黑盒的 Agent 评估框架。',
};

export function generateStaticParams() {
  return i18n.languages.map((lang) => ({ lang }));
}

export default async function Layout({
  params,
  children,
}: LayoutProps<'/[lang]'>) {
  const { lang } = await params;

  return (
    <html lang={lang} className={inter.className} suppressHydrationWarning>
      <body className="flex min-h-screen flex-col">
        <RootProvider
          i18n={i18nProvider(translations, lang)}
          search={{ options: { type: 'static', api: '/api/search.json' } }}
        >
          {children}
        </RootProvider>
      </body>
    </html>
  );
}
