import { docsLlms } from '@/lib/source';

export const revalidate = false;
export const dynamic = 'force-static';

export async function GET() {
  return (await docsLlms.serve('/llms-full.txt'))!;
}
