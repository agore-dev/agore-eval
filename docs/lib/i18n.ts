import { defineI18n } from 'fumadocs-core/i18n';

export const i18n = defineI18n({
  defaultLanguage: 'zh',
  languages: ['zh', 'en'],
  // Static export cannot rewrite `/docs` to `/zh/docs` through middleware, so
  // every locale keeps an explicit prefix. `/` is redirected to `/zh` by
  // public/_redirects on Cloudflare Pages.
  hideLocale: 'never',
  parser: 'dir',
  fallbackLanguage: 'zh',
});
