import { AgoreFooter } from '@/components/agore/agore-footer';

/** Shared registry footer for every landing and feature page. */
export function SiteFooter({ lang }: { lang: string }) {
  const isZh = lang === 'zh';
  const href = (path: string) => `/${lang}${path}`;
  return (
    <AgoreFooter
      productName="Agore Eval"
      productLabel="EVAL"
      homeHref={`/${lang}`}
      brandLabel={isZh ? 'Agore Eval 首页' : 'Agore Eval home'}
      tagline={
        isZh
          ? '无侵入、黑盒的 Agent 评测框架'
          : 'Non-intrusive, black-box agent evaluation'
      }
      note="Apache-2.0"
      columns={[
        {
          title: isZh ? '参考' : 'Reference',
          links: [
            { label: isZh ? '评估' : 'Evaluate', href: href('/evaluate') },
            { label: isZh ? '流量录制' : 'Recording', href: href('/recording') },
            { label: isZh ? '快速开始' : 'Quickstart', href: href('/quickstart') },
            { label: isZh ? '参考概览' : 'Reference', href: href('/docs') },
            { label: isZh ? 'CLI 参考' : 'CLI reference', href: href('/docs/reference/cli') },
            {
              label: isZh ? '参与贡献' : 'Contributing',
              href: 'https://github.com/agore-dev/agore-eval/blob/main/CONTRIBUTING.md',
              external: true,
            },
          ],
        },
        {
          title: isZh ? '生态' : 'Ecosystem',
          links: [
            {
              label: 'GitHub',
              href: 'https://github.com/agore-dev/agore-eval',
              external: true,
            },
            { label: 'Agore', href: `https://agore.dev/${lang}`, external: true },
            {
              label: 'Agore Skill',
              href: `https://skill.agore.dev/${lang}`,
              external: true,
            },
          ],
        },
      ]}
    />
  );
}
