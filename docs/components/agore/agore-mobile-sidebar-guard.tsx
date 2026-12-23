'use client';

import { useEffect } from 'react';
import { useSidebar } from 'fumadocs-ui/layouts/docs/slots/sidebar';
import { useI18n } from 'fumadocs-ui/contexts/i18n';
import { activateModalDialog } from '@/components/agore/modal-behavior';

/** Applies modal dialog behavior to Fumadocs' mobile docs sidebar drawer. */
export function AgoreMobileSidebarGuard() {
  const { open, setOpen, mode } = useSidebar();
  const { locale } = useI18n();

  useEffect(() => {
    if (!open || mode !== 'drawer') return;
    let cleanup: (() => void) | undefined;
    let raf = 0;
    let tries = 0;

    const setup = () => {
      const drawer = document.getElementById('nd-sidebar-mobile');
      if (!drawer) {
        if (tries++ < 30) raf = requestAnimationFrame(setup);
        return;
      }
      const label = locale === 'zh' ? '文档导航' : 'Documentation navigation';
      drawer.setAttribute('role', 'dialog');
      drawer.setAttribute('aria-modal', 'true');
      drawer.setAttribute('aria-label', label);
      const closeButton = drawer.querySelector<HTMLElement>('button[aria-controls="nd-sidebar-mobile"]');
      const triggers = Array.from(document.querySelectorAll<HTMLElement>('button[aria-controls="nd-sidebar-mobile"]'));
      const returnTarget = triggers.find((trigger) => !drawer.contains(trigger) && trigger.getClientRects().length > 0) ?? null;
      cleanup = activateModalDialog({
        container: drawer,
        onClose: () => setOpen(false),
        initialFocus: closeButton,
        returnFocus: returnTarget,
        ariaLabel: label,
      });
    };

    raf = requestAnimationFrame(setup);
    return () => {
      cancelAnimationFrame(raf);
      cleanup?.();
    };
  }, [open, mode, setOpen, locale]);

  return null;
}
