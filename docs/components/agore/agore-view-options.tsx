'use client';

import { useMemo, type ReactNode } from 'react';
import { usePathname } from 'next/navigation';
import { ExternalLink, FileText } from 'lucide-react';
import { useI18n } from 'fumadocs-ui/contexts/i18n';
import { buttonVariants } from 'fumadocs-ui/components/ui/button';
import { Popover, PopoverContent, PopoverTrigger } from 'fumadocs-ui/components/ui/popover';
import { cn } from '@/lib/utils';

export interface AgoreViewOptionsPopoverProps {
  markdownUrl?: string;
  githubUrl?: string;
  pageUrl?: string;
  className?: string;
  children?: ReactNode;
}

function withBasePath(href: string) {
  if (/^\w+:|^\/\//.test(href)) return href;
  return `${(import.meta.env?.BASE_URL ?? '').replace(/\/$/, '')}${href}`;
}

/** Accessible, localized page-actions popover. */
export function AgoreViewOptionsPopover({
  markdownUrl,
  githubUrl,
  pageUrl: pageUrlProp,
  className,
  children,
}: AgoreViewOptionsPopoverProps) {
  const { locale } = useI18n();
  const pathname = usePathname();
  const isZh = locale === 'zh';
  const labels = isZh
    ? {
        open: '打开',
        github: '在 GitHub 中打开',
        markdown: '以 Markdown 查看',
        scira: '在 Scira AI 中打开',
        chatgpt: '在 ChatGPT 中打开',
        claude: '在 Claude 中打开',
        cursor: '在 Cursor 中打开',
      }
    : {
        open: 'Open',
        github: 'Open in GitHub',
        markdown: 'View as Markdown',
        scira: 'Open in Scira AI',
        chatgpt: 'Open in ChatGPT',
        claude: 'Open in Claude',
        cursor: 'Open in Cursor',
      };

  const items = useMemo(() => {
    const pageUrl = pageUrlProp ?? (typeof window === 'undefined' ? pathname : window.location.origin + window.location.pathname);
    const q = isZh ? `阅读 ${pageUrl}，我想就它提问。` : `Read ${pageUrl}, I want to ask questions about it.`;
    const result: { title: string; href: string; icon: ReactNode }[] = [];
    if (githubUrl) result.push({ title: labels.github, href: githubUrl, icon: <ExternalLink className="size-4" /> });
    if (markdownUrl) result.push({ title: labels.markdown, href: withBasePath(markdownUrl), icon: <FileText className="size-4" /> });
    result.push(
      { title: labels.scira, href: `https://scira.ai/?${new URLSearchParams({ q })}`, icon: <ExternalLink className="size-4" /> },
      {
        title: labels.chatgpt,
        href: `https://chatgpt.com/?${new URLSearchParams({ prompt: q, hints: 'search' })}`,
        icon: <ExternalLink className="size-4" />,
      },
      { title: labels.claude, href: `https://claude.ai/new?${new URLSearchParams({ q })}`, icon: <ExternalLink className="size-4" /> },
      {
        title: labels.cursor,
        href: `https://cursor.com/link/prompt?${new URLSearchParams({ text: q })}`,
        icon: <ExternalLink className="size-4" />,
      },
    );
    return result;
  }, [githubUrl, markdownUrl, pathname, pageUrlProp, labels.github, labels.markdown, labels.scira, labels.chatgpt, labels.claude, labels.cursor, isZh]);

  return (
    <Popover>
      <PopoverTrigger
        aria-haspopup="dialog"
        className={cn(buttonVariants({ variant: 'secondary', size: 'sm' }), 'gap-2 text-[15px] data-[popup-open]:bg-fd-accent data-[popup-open]:text-fd-accent-foreground', className)}
      >
        {children ?? labels.open}
      </PopoverTrigger>
      <PopoverContent
        aria-label={labels.open}
        className="flex flex-col rounded-none border-foreground/20 bg-fd-popover backdrop-blur-none"
      >
        {items.map((item) => (
          <a
            key={item.href}
            href={item.href}
            rel="noreferrer noopener"
            target="_blank"
            className="inline-flex items-center gap-2 rounded-none p-2 text-sm hover:bg-fd-accent hover:text-fd-accent-foreground [&_svg]:size-4"
          >
            {item.icon}
            {item.title}
            <ExternalLink className="ms-auto size-3.5 text-fd-muted-foreground" aria-hidden="true" />
          </a>
        ))}
      </PopoverContent>
    </Popover>
  );
}
