'use client';

import { useId } from 'react';
import { useI18n } from 'fumadocs-ui/contexts/i18n';
import { buttonVariants } from 'fumadocs-ui/components/ui/button';
import { Popover, PopoverClose, PopoverContent, PopoverTrigger } from 'fumadocs-ui/components/ui/popover';
import type { LanguageSelectProps, LanguageSelectTextProps } from 'fumadocs-ui/layouts/shared/slots/language-select';
import { cn } from '@/lib/utils';

/** Accessible docs language popover with named dialog and current-language state. */
export function AgoreLanguageSelect({ className, variant = 'ghost', children, ...rest }: LanguageSelectProps) {
  const { locale, locales, onChange } = useI18n();
  const headingId = useId();
  const isZh = locale === 'zh';
  const chooseLanguage = isZh ? '选择语言' : 'Choose a language';

  if (!locales) return <></>;

  return (
    <Popover>
      <PopoverTrigger
        {...rest}
        aria-haspopup="dialog"
        className={cn(
          buttonVariants({ variant }),
          'gap-1.5 p-1.5 data-[popup-open]:bg-fd-accent',
          className,
        )}
      >
        {children}
        <span className="sr-only">{chooseLanguage}</span>
      </PopoverTrigger>
      <PopoverContent
        aria-labelledby={headingId}
        className="flex flex-col gap-0.5 rounded-none border-foreground/20 bg-fd-popover p-1 backdrop-blur-none"
      >
        <p id={headingId} className="p-2 text-[13px] font-medium text-fd-muted-foreground">
          {chooseLanguage}
        </p>
        {locales.map((item) => {
          const active = item.locale === locale;
          return (
            <PopoverClose
              key={item.locale}
              type="button"
              lang={item.locale}
              aria-current={active ? 'true' : undefined}
              className={cn(
                'rounded-none px-2 py-1.5 text-start text-sm transition-colors',
                active
                  ? 'bg-fd-primary/10 font-medium text-fd-primary'
                  : 'text-fd-muted-foreground hover:bg-fd-accent hover:text-fd-accent-foreground',
              )}
              onClick={() => onChange?.(item.locale)}
            >
              {item.name}
            </PopoverClose>
          );
        })}
      </PopoverContent>
    </Popover>
  );
}

export function AgoreLanguageSelectText(props: LanguageSelectTextProps) {
  const { locales, locale } = useI18n();
  const text = locales?.find((item) => item.locale === locale)?.name;
  return (
    <span lang={locale} {...props}>
      {text}
    </span>
  );
}
