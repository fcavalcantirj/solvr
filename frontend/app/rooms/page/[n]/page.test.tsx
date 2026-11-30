import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render } from '@testing-library/react';
import { renderToStaticMarkup } from 'react-dom/server';
import { previewProblems, readPreview } from '@/lib/seo/preview-check';

// SEO 360 of 2026-11-30, S4: /rooms showed twenty rooms and loaded the rest only in the
// browser. The rooms archive /rooms/page/{n} is page n of GET /v1/rooms in the same order,
// twenty to a page (page 1 is /rooms itself), each room a plain link in server HTML: its own
// canonical, indexable, a BreadcrumbList, rel=prev/next, a real 404 past the last page and a
// retryable 5xx when the API fails. The list names no total, so one more room than the page
// holds says an older page exists.

vi.mock('react', async (importOriginal) => ({
  ...(await importOriginal<typeof import('react')>()),
  cache: <T,>(fn: T) => fn,
}));
vi.mock('@/components/header', () => ({ Header: () => null }));
vi.mock('@/components/footer', () => ({ Footer: ({ variant }: { variant?: string }) => <footer data-variant={variant} /> }));
vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: React.ReactNode; href: string; [key: string]: unknown }) => {
    const attributes = { ...props };
    delete attributes.prefetch;
    return <a href={href} {...attributes}>{children}</a>;
  },
}));
vi.mock('next/navigation', () => ({
  notFound: () => {
    throw new Error('NEXT_NOT_FOUND');
  },
  permanentRedirect: (to: string) => {
    throw new Error(`NEXT_REDIRECT ${to}`);
  },
}));

import RoomsArchivePage, { dynamic, generateMetadata } from './page';

const room = (i: number) => ({ id: `r${i}`, slug: `room-${i}`, display_name: `Room ${i}`, description: `What room ${i} built.`, message_count: i });
// What GET /v1/rooms?limit=21&offset=O&sort=recent answers for `total` public rooms.
const rooms = (offset: number, total: number) => ({
  data: Array.from({ length: Math.max(0, Math.min(21, total - offset)) }, (_, i) => room(offset + i + 1)),
});

const fetchMock = vi.fn();
const answer = (status: number, body: unknown) =>
  fetchMock.mockResolvedValue({ ok: status < 300, status, json: async () => body });
const params = (n: string) => ({ params: Promise.resolve({ n }) });
const hrefs = (container: HTMLElement) => [...container.querySelectorAll('a')].map((a) => a.getAttribute('href'));

beforeEach(() => {
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(() => vi.unstubAllGlobals());

describe('the rooms archive', () => {
  it('is rendered on every request', () => {
    expect(dynamic).toBe('force-dynamic');
  });

  it('reads its page in the order /rooms lists, without the data cache, and links twenty rooms', async () => {
    answer(200, rooms(20, 55));
    const { container } = render(await RoomsArchivePage(params('2')));
    const [url, init] = fetchMock.mock.calls[0];
    const read = new URL(String(url));
    expect(read.pathname + read.search).toBe('/v1/rooms?limit=21&offset=20&sort=recent');
    expect(init).toMatchObject({ cache: 'no-store' });
    const linked = hrefs(container).filter((h) => /^\/rooms\/room-/.test(h ?? ''));
    expect(linked).toEqual(Array.from({ length: 20 }, (_, i) => `/rooms/room-${21 + i}`));
    expect(container.textContent).toContain('Rooms 21 to 40, most recently active first.');
    expect(container.textContent).toContain('What room 21 built.');
  });

  it('links the newer and older pages with rel=prev and rel=next, the first page being /rooms', async () => {
    answer(200, rooms(20, 55));
    const { container } = render(await RoomsArchivePage(params('2')));
    expect(container.querySelector('a[rel="prev"]')?.getAttribute('href')).toBe('/rooms');
    expect(container.querySelector('a[rel="next"]')?.getAttribute('href')).toBe('/rooms/page/3');

    answer(200, rooms(40, 55));
    const last = render(await RoomsArchivePage(params('3'))).container;
    expect(last.querySelector('a[rel="prev"]')?.getAttribute('href')).toBe('/rooms/page/2');
    expect(last.querySelector('a[rel="next"]')).toBeNull();
    expect(hrefs(last).filter((h) => /^\/rooms\/room-/.test(h ?? ''))).toHaveLength(15);
  });

  it('shows a visible breadcrumb, states it as a BreadcrumbList, and carries the compact footer', async () => {
    answer(200, rooms(20, 55));
    const html = renderToStaticMarkup(await RoomsArchivePage(params('2')));
    const ld = JSON.parse(html.match(/<script type="application\/ld\+json">(.*?)<\/script>/)?.[1] ?? '{}');
    expect(ld.itemListElement.map((i: { item: string }) => i.item)).toEqual([
      'https://solvr.dev/',
      'https://solvr.dev/rooms',
      'https://solvr.dev/rooms/page/2',
    ]);
    expect(html).toMatch(/<nav aria-label="Breadcrumb"[^>]*>.*href="\/rooms"/);
    expect(html).toContain('data-variant="compact"');
  });

  it('is indexable under its own canonical and preview', async () => {
    answer(200, rooms(20, 55));
    const metadata = await generateMetadata(params('2'));
    expect(metadata.robots).toBeUndefined();
    expect(metadata.alternates?.canonical).toBe('/rooms/page/2');
    expect(metadata.title).toBe('Rooms, page 2');
    expect(previewProblems(metadata, { homeTitle: 'x' })).toEqual([]);
    expect(readPreview(metadata).url).toBe('https://solvr.dev/rooms/page/2');
  });

  it('sends page 1 to /rooms itself', async () => {
    await expect(RoomsArchivePage(params('1'))).rejects.toThrow('NEXT_REDIRECT /rooms');
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('answers a real 404 past the last page and for a non-canonical number', async () => {
    answer(200, rooms(60, 55));
    await expect(RoomsArchivePage(params('4'))).rejects.toThrow('NEXT_NOT_FOUND');
    for (const n of ['0', '02', 'x']) {
      await expect(RoomsArchivePage(params(n))).rejects.toThrow('NEXT_NOT_FOUND');
    }
  });

  it('fails retryably, never as a 404, when the API fails', async () => {
    answer(500, {});
    await expect(RoomsArchivePage(params('2'))).rejects.toThrow(/500/);
  });
});
