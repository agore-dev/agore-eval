'use client';

import { useEffect, useMemo, useState } from 'react';
import { useI18n } from 'fumadocs-ui/contexts/i18n';
import { useDocsSearch } from 'fumadocs-core/search/client';
import { staticClient } from 'fumadocs-core/search/client/orama-static';
import {
  SearchDialog,
  SearchDialogClose,
  SearchDialogContent,
  SearchDialogFooter,
  SearchDialogHeader,
  SearchDialogIcon,
  SearchDialogInput,
  SearchDialogList,
  SearchDialogOverlay,
  TagsList,
  TagsListItem,
} from 'fumadocs-ui/components/dialog/search';
import type { DefaultSearchDialogProps } from 'fumadocs-ui/components/dialog/search-default';
import { activateModalDialog } from '@/components/agore/modal-behavior';

/** Accessible modal search dialog; keeps focus contained and localizes close labels. */
export function AgoreSearchDialog({
  open,
  onOpenChange,
  dialogHandle,
  api,
  delayMs,
  links = [],
  defaultTag,
  tags = [],
  allowClear = false,
  footer,
}: DefaultSearchDialogProps) {
  const { locale } = useI18n();
  const isZh = locale === 'zh';
  const [tag, setTag] = useState(defaultTag);
  const client = useMemo(() => staticClient({ from: api, locale, tag }), [api, locale, tag]);
  const search = useDocsSearch({ client, delayMs });
  const defaultItems = useMemo(
    () =>
      links.length === 0
        ? null
        : links.map(([name, link]) => ({
            type: 'page' as const,
            id: name,
            content: name,
            url: link,
          })),
    [links],
  );

  const closeLabel = isZh ? '关闭搜索' : 'Close search';

  useEffect(() => {
    if (!open) return;
    let cleanup: (() => void) | undefined;
    let raf = 0;
    let tries = 0;

    const setup = () => {
      const container = document.getElementById('fd-search-dialog-content');
      if (!container) {
        if (tries++ < 30) raf = requestAnimationFrame(setup);
        return;
      }
      const input = container.querySelector<HTMLElement>('input');
      const triggers = Array.from(document.querySelectorAll<HTMLElement>('[data-search-full], [data-search]'));
      const returnTarget = triggers.find((trigger) => !container.contains(trigger) && trigger.getClientRects().length > 0) ?? null;
      cleanup = activateModalDialog({
        container,
        onClose: () => onOpenChange(false),
        initialFocus: input,
        returnFocus: returnTarget,
        ariaLabel: isZh ? '搜索' : 'Search',
      });
    };

    raf = requestAnimationFrame(setup);
    return () => {
      cancelAnimationFrame(raf);
      cleanup?.();
    };
  }, [open, onOpenChange, isZh]);

  return (
    <SearchDialog
      {...search}
      open={open}
      onOpenChange={onOpenChange}
      dialogHandle={dialogHandle}
    >
      <SearchDialogOverlay />
      <SearchDialogContent aria-modal="true" data-agore-search-dialog="">
        <SearchDialogHeader>
          <SearchDialogIcon />
          <SearchDialogInput />
          <SearchDialogClose aria-label={closeLabel}>
            <span lang="en">ESC</span>
          </SearchDialogClose>
        </SearchDialogHeader>
        <SearchDialogList defaultItems={defaultItems} />
        <SearchDialogFooter>
          {tags.length > 0 && (
            <TagsList tag={tag} onTagChange={setTag} allowClear={allowClear}>
              {tags.map((item) => (
                <TagsListItem key={item.value} value={item.value}>
                  {item.name}
                </TagsListItem>
              ))}
            </TagsList>
          )}
          {footer}
        </SearchDialogFooter>
      </SearchDialogContent>
    </SearchDialog>
  );
}
