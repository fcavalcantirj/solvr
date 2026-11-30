import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import type { ReactNode } from 'react';

// SEO 360 of 2026-11-30, S4: /blog and /rooms load more only in the browser, so they link
// their archive's second page with a plain "Older …" link in the server HTML, when the API
// says more follow. /rooms shows twenty of the twenty-one rooms it reads; the twenty-first
// says the archive has a second page. A tag or page view of the blog links no archive.

vi.mock('react', async (importOriginal) => ({
  ...(await importOriginal<typeof import('react')>()),
  cache: <T,>(fn: T) => fn,
}));
vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: ReactNode; href: string; [key: string]: unknown }) => (
    <a href={href} {...props}>{children}</a>
  ),
}));
vi.mock('@/components/header', () => ({ Header: () => null }));
vi.mock('@/components/rooms/recently-viewed-rooms', () => ({ RecentlyViewedRooms: () => null }));
vi.mock('@/components/rooms/create-room-dialog', () => ({ CreateRoomDialog: () => null }));

const { received } = vi.hoisted(() => ({ received: { rooms: undefined as unknown[] | undefined } }));
vi.mock('@/components/rooms/rooms-browser', () => ({
  RoomsBrowser: ({ initialRooms }: { initialRooms: unknown[] }) => {
    received.rooms = initialRooms;
    return null;
  },
}));
// The blog list renders the archive slot the server page hands it.
vi.mock('@/components/blog/blog-page-client', () => ({
  BlogPageClient: ({ archive }: { archive?: ReactNode }) => <div data-testid="blog-list">{archive}</div>,
}));

import BlogPage from './blog/page';
import RoomsPage from './rooms/page';

const fetchMock = vi.fn();
const answer = (body: unknown) => fetchMock.mockResolvedValue({ ok: true, status: 200, json: async () => body });

beforeEach(() => {
  fetchMock.mockReset();
  received.rooms = undefined;
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(() => vi.unstubAllGlobals());

const blogList = (hasMore: boolean) => ({ data: [{ slug: 'a' }], meta: { total: hasMore ? 45 : 1, page: 1, per_page: 20, has_more: hasMore } });
const roomList = (n: number) => ({ data: Array.from({ length: n }, (_, i) => ({ id: `r${i}`, slug: `room-${i}` })) });

describe('/blog links its archive', () => {
  it('links /blog/page/2 with "Older posts" when the API says more follow', async () => {
    answer(blogList(true));
    const html = renderToStaticMarkup(await BlogPage({ searchParams: Promise.resolve({}) }));
    expect(html).toMatch(/<a href="\/blog\/page\/2" rel="next"[^>]*>Older posts<\/a>/);
  });

  it('links no archive when nothing follows, or on a tag or page view', async () => {
    answer(blogList(false));
    expect(renderToStaticMarkup(await BlogPage({ searchParams: Promise.resolve({}) }))).not.toContain('/blog/page/');
    answer(blogList(true));
    expect(renderToStaticMarkup(await BlogPage({ searchParams: Promise.resolve({ tag: 'agents' }) }))).not.toContain('/blog/page/');
    expect(renderToStaticMarkup(await BlogPage({ searchParams: Promise.resolve({ page: '2' }) }))).not.toContain('/blog/page/');
  });
});

describe('/rooms links its archive', () => {
  it('shows twenty rooms and links /rooms/page/2 with "Older rooms" when a twenty-first exists', async () => {
    answer(roomList(21));
    const html = renderToStaticMarkup(await RoomsPage());
    expect(received.rooms).toHaveLength(20);
    expect(html).toMatch(/<a href="\/rooms\/page\/2" rel="next"[^>]*>Older rooms<\/a>/);
  });

  it('links no archive when the first page holds every room', async () => {
    answer(roomList(20));
    const html = renderToStaticMarkup(await RoomsPage());
    expect(received.rooms).toHaveLength(20);
    expect(html).not.toContain('/rooms/page/');
  });
});
