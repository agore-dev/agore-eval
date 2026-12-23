'use client';

import { useEffect } from 'react';
import { useI18n } from 'fumadocs-ui/contexts/i18n';

/** Gives the Fumadocs desktop table of contents a named complementary landmark. */
export function AgoreDocsLandmarks() {
  const { locale } = useI18n();
  useEffect(() => {
    const label = locale === 'zh' ? '本页内容' : 'On this page';
    let raf = 0;
    let tries = 0;
    const apply = () => {
      const toc = document.getElementById('nd-toc');
      if (!toc) {
        if (tries++ < 30) raf = requestAnimationFrame(apply);
        return;
      }
      toc.setAttribute('role', 'complementary');
      toc.setAttribute('aria-label', label);
    };
    raf = requestAnimationFrame(apply);
    return () => cancelAnimationFrame(raf);
  }, [locale]);
  return null;
}
