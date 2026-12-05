import { source } from '@/lib/source';
import { createFromSource } from 'fumadocs-core/search/server';

// Static export has no server. `staticGET` writes the whole search database to
// one JSON file at build time; the browser downloads it and searches locally.
const search = createFromSource(source);

export const dynamic = 'force-static';
export const GET = search.staticGET;
