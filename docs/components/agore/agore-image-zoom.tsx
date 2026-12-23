'use client';

import type { ComponentProps } from 'react';
import { ImageZoom } from 'fumadocs-ui/components/image-zoom';
import { useI18n } from 'fumadocs-ui/contexts/i18n';

export type AgoreImageZoomProps = ComponentProps<typeof ImageZoom>;

/** ImageZoom wrapper with localized zoom/unzoom accessible labels. */
export function AgoreImageZoom({ rmiz, ...props }: AgoreImageZoomProps) {
  const { locale } = useI18n();
  const isZh = locale === 'zh';
  return (
    <ImageZoom
      {...props}
      rmiz={{
        a11yNameButtonZoom: isZh ? '放大图片' : 'Expand image',
        a11yNameButtonUnzoom: isZh ? '缩小图片' : 'Minimize image',
        ...rmiz,
      } as AgoreImageZoomProps['rmiz']}
    />
  );
}
