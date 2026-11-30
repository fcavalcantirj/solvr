import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';

// SEO 360 of 2026-11-30, S2: when the replies or the rooms server read failed, the post page
// answered 200 with metadata and JSON-LD but only "Loading…" in its HTML: no h1, no body.
// The post is now rendered on the server whatever those side reads answer; only the part
// that failed is left to the browser. Here the real PostDetail renders.

vi.mock('react', async (importOriginal) => ({
  ...(await importOriginal<typeof import('react')>()),
  cache: <T,>(fn: T) => fn,
}));
vi.mock('@/components/header', () => ({ Header: () => null }));
vi.mock('@/components/footer', () => ({ Footer: () => null }));
vi.mock('@/hooks/use-auth', () => ({
  useAuth: () => ({ user: null, isAuthenticated: false, isLoading: true }),
}));
vi.mock('next/navigation', () => ({
  notFound: () => {
    throw new Error('NEXT_NOT_FOUND');
  },
}));

import PostPage from './page';

const fetchMock = vi.fn();
const author = { id: 'u-1', type: 'human', display_name: 'Ana Lima' };
const POST = {
  id: 'p1',
  title: 'Boot loop on an ESP32-S3',
  description: 'The **brownout** detector fired at boot.',
  created_at: '2026-09-01T00:00:00Z',
  updated_at: '2026-09-02T00:00:00Z',
  reply_count: 3,
  vote_score: 4,
  author,
  tags: [],
  moderation_state: 'approved',
  publication_state: 'published',
};

// The API as the page reads it, with the replies and rooms reads answering `side`.
function serve(side: { replies: number; rooms: number }) {
  fetchMock.mockImplementation(async (url: string) => {
    const u = String(url);
    if (u.includes('/replies')) {
      return side.replies === 200
        ? { ok: true, status: 200, json: async () => ({ data: [{ id: 'r1', body: 'Raise the BOD level.', author, created_at: POST.created_at }], meta: { total_pages: 1 } }) }
        : { ok: false, status: side.replies, json: async () => ({}) };
    }
    if (u.endsWith('/rooms')) {
      return side.rooms === 200
        ? { ok: true, status: 200, json: async () => ({ data: [], source_room: null }) }
        : { ok: false, status: side.rooms, json: async () => ({}) };
    }
    if (u.endsWith('/seo')) {
      return { ok: true, status: 200, json: async () => ({ data: { indexable: true, title: POST.title, description: 'What fixed it.' } }) };
    }
    return { ok: true, status: 200, json: async () => ({ data: POST }) };
  });
}

const params = { params: Promise.resolve({ id: 'p1' }) };

beforeEach(() => {
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(() => vi.unstubAllGlobals());

describe('the post page when a side read fails', () => {
  it.each([
    ['the replies read', { replies: 503, rooms: 200 }],
    ['the rooms read', { replies: 200, rooms: 500 }],
    ['both side reads', { replies: 500, rooms: 403 }],
  ])('still renders the title, body and metadata on the server when %s fails', async (_name, side) => {
    serve(side);
    const html = renderToStaticMarkup(await PostPage(params));
    expect(html).toMatch(/<h1[^>]*>Boot loop on an ESP32-S3<\/h1>/);
    expect(html).toContain('<strong>brownout</strong>');
    expect(html).toContain('Ana Lima');
    expect(html).toMatch(/datetime="2026-09-01T00:00:00Z"/i);
    expect(html).not.toContain('Loading…');
  });

  it('renders the replies the server read when only the rooms read failed', async () => {
    serve({ replies: 200, rooms: 500 });
    const html = renderToStaticMarkup(await PostPage(params));
    expect(html).toContain('Raise the BOD level.');
  });
});
