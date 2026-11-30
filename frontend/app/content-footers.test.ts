import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

// SEO 360 of 2026-11-30, S5: the content and collection templates had no footer, so on them
// a crawler found no link to the pages only the footer links (Data, About, Blog, Terms,
// Privacy...). Each now closes with the compact footer (components/footer.tsx). The pages
// render it in their own tests too; this pins every template, server or client, in one place.

const TEMPLATES = [
  'app/posts/page.tsx',
  'app/posts/[id]/page.tsx',
  'app/posts/page/[n]/page.tsx',
  'app/posts/[id]/replies/[page]/page.tsx',
  'app/rooms/page.tsx',
  'app/rooms/[slug]/page.tsx',
  'app/rooms/[slug]/history/[page]/page.tsx',
  'app/rooms/page/[n]/page.tsx',
  'app/blog/page/[n]/page.tsx',
  'app/agents/page.tsx',
  'app/agents/[id]/page.tsx',
  'app/users/page.tsx',
  'app/users/[id]/page.tsx',
  'app/leaderboard/page.tsx',
  'app/data/data-page-client.tsx',
];

describe('content and collection templates', () => {
  it.each(TEMPLATES)('%s closes with the compact footer', (file) => {
    const source = readFileSync(join(process.cwd(), file), 'utf8');
    expect(source).toMatch(/import \{ Footer \} from ["']@\/components\/footer["']/);
    expect(source).toMatch(/<\/main>\s*<Footer variant="compact" \/>/);
  });
});
