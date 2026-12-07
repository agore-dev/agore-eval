import { createMDX } from 'fumadocs-mdx/next';

const withMDX = createMDX();

/** @type {import('next').NextConfig} */
const config = {
  reactStrictMode: true,
  // The documentation site is a fully static export served by Cloudflare Pages.
  output: 'export',
  // Static export has no image optimization server, so images are copied as-is.
  images: {
    unoptimized: true,
  },
};

export default withMDX(config);
