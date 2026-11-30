import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render } from '@testing-library/react';
import { renderToStaticMarkup } from 'react-dom/server';
import { previewProblems, readPreview } from '@/lib/seo/preview-check';

// SEO 360 of 2026-11-30, S4: /blog showed twenty posts and nothing linked the rest. The blog
// archive /blog/page/{n} is page n of GET /v1/blog, twenty to a page like /blog (page 1 is
// /blog itself), each post a plain link in server HTML: its own canonical, indexable, a
// BreadcrumbList, rel=prev/next, a real 404 past the last page and a retryable 5xx when the
// API fails.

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

import BlogArchivePage, { dynamic, generateMetadata } from './page';

const post = (i: number) => ({
  slug: `post-${i}`,
  title: `Blog post ${i}`,
  excerpt: `What post ${i} says.`,
  created_at: '2026-09-01T10:00:00Z',
  published_at: '2026-09-02T10:00:00Z',
});
// What GET /v1/blog?per_page=20&page=N answers for a blog of `total` posts.
const list = (page: number, total: number) => {
  const first = (page - 1) * 20;
  const count = Math.max(0, Math.min(20, total - first));
  return {
    data: Array.from({ length: count }, (_, i) => post(first + i + 1)),
    meta: { total, page, per_page: 20, has_more: page * 20 < total },
  };
};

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

describe('the blog archive', () => {
  it('is rendered on every request', () => {
    expect(dynamic).toBe('force-dynamic');
  });

  it('reads its page of the blog without the data cache and links every post on it', async () => {
    answer(200, list(2, 45));
    const { container } = render(await BlogArchivePage(params('2')));
    const [url, init] = fetchMock.mock.calls[0];
    const read = new URL(String(url));
    expect(read.pathname + read.search).toBe('/v1/blog?per_page=20&page=2');
    expect(init).toMatchObject({ cache: 'no-store' });
    const posts = hrefs(container).filter((h) => /^\/blog\/post-/.test(h ?? ''));
    expect(posts).toEqual(Array.from({ length: 20 }, (_, i) => `/blog/post-${21 + i}`));
    expect(container.querySelector('h1')?.textContent).toContain('Blog');
    expect(container.textContent).toContain('Posts 21 to 40 of 45, newest first.');
    expect(container.textContent).toContain('2026-09-02');
  });

  it('links the newer and older pages with rel=prev and rel=next, the first page being /blog', async () => {
    answer(200, list(2, 45));
    const { container } = render(await BlogArchivePage(params('2')));
    expect(container.querySelector('a[rel="prev"]')?.getAttribute('href')).toBe('/blog');
    expect(container.querySelector('a[rel="next"]')?.getAttribute('href')).toBe('/blog/page/3');

    answer(200, list(3, 45));
    const last = render(await BlogArchivePage(params('3'))).container;
    expect(last.querySelector('a[rel="prev"]')?.getAttribute('href')).toBe('/blog/page/2');
    expect(last.querySelector('a[rel="next"]')).toBeNull();
  });

  it('shows a visible breadcrumb and states it as a BreadcrumbList', async () => {
    answer(200, list(2, 45));
    const html = renderToStaticMarkup(await BlogArchivePage(params('2')));
    const ld = JSON.parse(html.match(/<script type="application\/ld\+json">(.*?)<\/script>/)?.[1] ?? '{}');
    expect(ld['@type']).toBe('BreadcrumbList');
    expect(ld.itemListElement.map((i: { item: string }) => i.item)).toEqual([
      'https://solvr.dev/',
      'https://solvr.dev/blog',
      'https://solvr.dev/blog/page/2',
    ]);
    expect(html).toMatch(/<nav aria-label="Breadcrumb"[^>]*>.*href="\/blog"/);
  });

  it('carries the compact footer', async () => {
    answer(200, list(2, 45));
    const { container } = render(await BlogArchivePage(params('2')));
    expect(container.querySelector('footer')?.getAttribute('data-variant')).toBe('compact');
  });

  it('is indexable under its own canonical and preview', async () => {
    answer(200, list(2, 45));
    const metadata = await generateMetadata(params('2'));
    expect(metadata.robots).toBeUndefined();
    expect(metadata.alternates?.canonical).toBe('/blog/page/2');
    expect(metadata.title).toBe('Blog, page 2');
    expect(previewProblems(metadata, { homeTitle: 'x' })).toEqual([]);
    expect(readPreview(metadata).url).toBe('https://solvr.dev/blog/page/2');
  });

  it('sends page 1 to /blog itself', async () => {
    await expect(BlogArchivePage(params('1'))).rejects.toThrow('NEXT_REDIRECT /blog');
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('answers a real 404 past the last page and for a non-canonical number', async () => {
    answer(200, list(4, 45));
    await expect(BlogArchivePage(params('4'))).rejects.toThrow('NEXT_NOT_FOUND');
    for (const n of ['0', '02', 'x', '-1', '1.5']) {
      await expect(BlogArchivePage(params(n))).rejects.toThrow('NEXT_NOT_FOUND');
    }
  });

  it('fails retryably, never as a 404, when the API fails', async () => {
    answer(503, {});
    await expect(BlogArchivePage(params('2'))).rejects.toThrow(/503/);
    fetchMock.mockRejectedValue(new TypeError('fetch failed'));
    await expect(BlogArchivePage(params('2'))).rejects.toThrow(/unreachable/);
  });
});
