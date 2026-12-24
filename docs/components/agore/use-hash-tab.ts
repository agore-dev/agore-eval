'use client';

import * as React from 'react';

/**
 * Hash-synchronised tab state: opening a page with a matching `#hash`
 * activates the tab and scrolls it into view; selecting a tab mirrors the
 * hash into the URL with `history.replaceState` (no history spam, no loops).
 */
export function useHashTab(
  ids: string[],
  initial: string,
): [string, (id: string) => void] {
  const [active, setActive] = React.useState(initial);
  const key = ids.join('\n');

  React.useEffect(() => {
    const list = key.split('\n');
    const apply = (hash: string, scroll: boolean) => {
      const id = decodeURIComponent(hash.replace(/^#/, ''));
      if (!list.includes(id)) return;
      setActive(id);
      if (scroll) {
        requestAnimationFrame(() => {
          document
            .getElementById(`tab-${id}`)
            ?.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
        });
      }
    };
    apply(window.location.hash, true);
    const onHashChange = () => apply(window.location.hash, true);
    window.addEventListener('hashchange', onHashChange);
    return () => window.removeEventListener('hashchange', onHashChange);
  }, [key]);

  const select = React.useCallback(
    (id: string) => {
      setActive(id);
      window.history.replaceState(null, '', `#${id}`);
    },
    [],
  );

  return [active, select];
}
