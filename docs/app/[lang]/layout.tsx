import { RootProvider } from 'fumadocs-ui/provider/next';
import { i18nProvider } from 'fumadocs-ui/i18n';
import '@fontsource-variable/inter';
import '@fontsource-variable/jetbrains-mono';
import '@fontsource/noto-serif/700.css';
import '@fontsource/noto-serif-sc/700.css';
import '../global.css';
import type { Metadata } from 'next';
import { appName, siteUrl } from '@/lib/shared';
import { translations } from '@/lib/layout.shared';
import { i18n } from '@/lib/i18n';
import { AgoreSearchDialog } from '@/components/agore/agore-search-dialog';

export const metadata: Metadata = {
  // Static export bakes absolute OG URLs at build time. Set
  // NEXT_PUBLIC_SITE_URL when the site moves to a custom domain.
  metadataBase: new URL(siteUrl),
  title: appName,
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
    <html lang={lang} suppressHydrationWarning>
      <body className="flex min-h-screen flex-col">
        <RootProvider
          i18n={i18nProvider(translations, lang)}
          search={{ SearchDialog: AgoreSearchDialog, options: { type: 'static' } }}
        >
          {children}
        </RootProvider>
      </body>
    </html>
  );
}
