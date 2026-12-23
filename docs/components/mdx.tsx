import defaultMdxComponents from 'fumadocs-ui/mdx';
import { File, Files, Folder } from 'fumadocs-ui/components/files';
import { Step, Steps } from 'fumadocs-ui/components/steps';
import { Tab as FumadocsTab, Tabs as FumadocsTabs } from 'fumadocs-ui/components/tabs';
import type { MDXComponents } from 'mdx/types';
import Link from 'next/link';
import type { ComponentProps, ReactNode } from 'react';
import { ApiKeySetup } from './api-key-setup';
import { AgoreMermaid } from '@/components/agore/agore-mermaid';
import { GifRecording } from '@/components/agore/gif-recording';
import { AgoreImageZoom } from '@/components/agore/agore-image-zoom';
import { Terminal } from './terminal';
import { cn } from '@/lib/utils';

type FramedImageProps = ComponentProps<typeof AgoreImageZoom> & { className?: string };

/** Square recording frame with a selective hard offset shadow and visible caption. */
function FramedImage({ caption, className, ...props }: FramedImageProps) {
  const rawSrc = props.src;
  const src =
    typeof rawSrc === 'string'
      ? rawSrc
      : rawSrc && typeof rawSrc === 'object' && 'src' in rawSrc
        ? String(rawSrc.src)
        : '';
  const isGif = /\.gif(?:[?#]|$)/i.test(src);
  const isRecording = /\/docs\/(?:terminal|report)\//.test(src);
  const isTerminalRecording = /\/docs\/terminal\//.test(src);

  if (isGif) {
    return (
      <GifRecording
        src={src}
        alt={typeof props.alt === 'string' ? props.alt : ''}
        width={typeof props.width === 'number' ? props.width : undefined}
        height={typeof props.height === 'number' ? props.height : undefined}
        caption={caption}
        className={className}
        title={typeof props.title === 'string' ? props.title : undefined}
      />
    );
  }

  return (
    <figure className={cn('not-prose my-6', className)}>
      <div
        data-recording-frame={isRecording ? 'true' : undefined}
        className={cn(
          'overflow-hidden rounded-none border border-foreground/20',
          isTerminalRecording ? 'bg-[#0a0f17]' : 'bg-card',
          isRecording && 'shadow-[5px_5px_0_var(--brand-periwinkle)]',
        )}
      >
        <AgoreImageZoom {...props} caption={caption} />
      </div>
      {caption ? (
        <figcaption className="mt-2 text-sm text-fd-muted-foreground">{caption}</figcaption>
      ) : null}
    </figure>
  );
}

function Card({
  icon,
  title,
  description,
  href,
  children,
  className,
}: {
  icon?: ReactNode;
  title?: ReactNode;
  description?: ReactNode;
  href?: string;
  children?: ReactNode;
  className?: string;
}) {
  const content = (
    <>
      {icon ? (
        <div className="mb-3 flex size-9 w-fit items-center justify-center border border-primary bg-brand-periwinkle-soft text-primary dark:bg-brand-periwinkle dark:text-[#111318] [&_svg]:size-4">
          {icon}
        </div>
      ) : null}
      {title ? <h3 className="not-prose mb-1 text-sm font-semibold">{title}</h3> : null}
      {description ? (
        <p className="my-0 text-sm text-fd-muted-foreground">{description}</p>
      ) : null}
      {children ? (
        <div className="text-sm leading-6 text-fd-muted-foreground">{children}</div>
      ) : null}
    </>
  );
  const classes = cn(
    'block bg-card p-4 text-fd-card-foreground transition-[transform,box-shadow,background-color] duration-150 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--focus-ring)]',
    href &&
      'hover:-translate-y-0.5 hover:bg-brand-periwinkle-soft/70 hover:shadow-[3px_3px_0_var(--brand-periwinkle)] active:translate-y-0 active:shadow-none dark:hover:bg-brand-periwinkle/10',
    className,
  );
  return href ? (
    <Link href={href} className={classes} data-card="true">
      {content}
    </Link>
  ) : (
    <div className={classes} data-card="true">
      {content}
    </div>
  );
}

function Cards({ children, className }: { children?: ReactNode; className?: string }) {
  return (
    <div
      className={cn(
        'not-prose my-4 grid grid-cols-1 gap-px border border-foreground/25 bg-border shadow-[6px_6px_0_var(--brand-periwinkle)] md:grid-cols-2',
        className,
      )}
    >
      {children}
    </div>
  );
}

function Tabs({ className, ...props }: ComponentProps<typeof FumadocsTabs>) {
  return (
    <FumadocsTabs
      {...props}
      className={cn(
        'nb-tabs my-6 gap-0 rounded-none border border-foreground/25 bg-muted/40',
        className,
      )}
    />
  );
}

function Tab({ className, ...props }: ComponentProps<typeof FumadocsTab>) {
  return (
    <FumadocsTab
      keepMounted
      {...props}
      className={cn('rounded-none border-t border-foreground/20 bg-card', className)}
    />
  );
}

export function getMDXComponents(components?: MDXComponents) {
  return {
    ...defaultMdxComponents,
    img: (props) => <FramedImage {...(props as any)} />,
    ImageZoom: FramedImage,
    Card,
    Cards,
    File,
    Files,
    Folder,
    Step,
    Steps,
    Tab,
    Tabs,
    Mermaid: AgoreMermaid,
    Terminal,
    ApiKeySetup,
    ...components,
  } satisfies MDXComponents;
}

export const useMDXComponents = getMDXComponents;

declare global {
  type MDXProvidedComponents = ReturnType<typeof getMDXComponents>;
}
