'use client';

import { useEffect, useRef, useState, type ReactNode } from 'react';
import { AgoreImageZoom } from '@/components/agore/agore-image-zoom';
import { Pause, Play } from 'lucide-react';
import { useI18n } from 'fumadocs-ui/contexts/i18n';
import { cn } from '@/lib/utils';

export interface GifRecordingProps {
  src: string;
  alt?: string;
  width?: number;
  height?: number;
  caption?: ReactNode;
  className?: string;
  title?: string;
}

/** Looping GIF recording with pause/play controls and a reduced-motion static poster. */
export function GifRecording({ src, alt = '', width, height, caption, className, title }: GifRecordingProps) {
  const { locale } = useI18n();
  const isZh = locale === 'zh';
  const pauseLabel = isZh ? '暂停' : 'Pause';
  const playLabel = isZh ? '播放' : 'Play';
  const [poster, setPoster] = useState<string | null>(null);
  const [playing, setPlaying] = useState(false);
  const userInteractedRef = useRef(false);

  useEffect(() => {
    let cancelled = false;
    const mediaQuery = window.matchMedia('(prefers-reduced-motion: reduce)');
    const syncPreference = () => {
      if (mediaQuery.matches) setPlaying(false);
    };
    syncPreference();
    mediaQuery.addEventListener('change', syncPreference);

    const image = new Image();
    image.decoding = 'async';
    image.onload = () => {
      if (cancelled) return;
      const canvas = document.createElement('canvas');
      const canvasWidth = image.naturalWidth || width || 860;
      const canvasHeight = image.naturalHeight || height || 300;
      canvas.width = canvasWidth;
      canvas.height = canvasHeight;
      const context = canvas.getContext('2d');
      if (context) {
        context.drawImage(image, 0, 0, canvasWidth, canvasHeight);
        try {
          setPoster(canvas.toDataURL('image/png'));
        } catch {
          setPoster(src);
        }
      } else {
        setPoster(src);
      }
      if (!mediaQuery.matches && !userInteractedRef.current) setPlaying(true);
    };
    image.onerror = () => {
      if (cancelled) return;
      setPoster(src);
      if (!mediaQuery.matches && !userInteractedRef.current) setPlaying(true);
    };
    image.src = src;

    return () => {
      cancelled = true;
      mediaQuery.removeEventListener('change', syncPreference);
    };
  }, [src, width, height]);

  const toggle = () => {
    userInteractedRef.current = true;
    setPlaying((value) => !value);
  };

  return (
    <figure className={cn('not-prose my-6', className)}>
      <div
        data-recording-frame="true"
        className="overflow-hidden rounded-none border border-foreground/20 bg-[#0a0f17] shadow-[5px_5px_0_var(--brand-periwinkle)]"
      >
        {playing ? (
          <AgoreImageZoom src={src} alt={alt} width={width} height={height} caption={caption} title={title} />
        ) : poster ? (
          <img
            src={poster}
            alt={alt}
            width={width}
            height={height}
            decoding="async"
            className="block h-auto w-full"
          />
        ) : (
          <div
            role="img"
            aria-label={alt}
            style={{ aspectRatio: width && height ? `${width} / ${height}` : undefined }}
            className="w-full bg-[#0a0f17]"
          />
        )}
      </div>
      <div className="mt-2 flex items-start justify-between gap-3">
        {caption ? <figcaption className="text-sm text-fd-muted-foreground">{caption}</figcaption> : <span />}
        <button
          type="button"
          onClick={toggle}
          aria-label={playing ? pauseLabel : playLabel}
          title={playing ? pauseLabel : playLabel}
          className="inline-flex shrink-0 items-center gap-1 rounded-none border border-foreground/25 bg-card px-2 py-1 font-mono text-[10px] font-medium text-foreground transition-colors hover:border-primary hover:text-primary"
        >
          {playing ? <Pause className="size-3" aria-hidden="true" /> : <Play className="size-3" aria-hidden="true" />}
          {playing ? pauseLabel : playLabel}
        </button>
      </div>
    </figure>
  );
}
