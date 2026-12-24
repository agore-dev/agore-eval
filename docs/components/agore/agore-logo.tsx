/**
 * Compatibility shim: the unified brand lockup lives in the registry file
 * `components/brand/logo.tsx` (synced from agore.dev). Keep the historical
 * `@/components/agore/agore-logo` import path working for site wrappers.
 */
export { AgoreLogo, AgoreMark, AgoreIcon } from '@/components/brand/logo';
